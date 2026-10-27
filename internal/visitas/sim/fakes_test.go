//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package sim

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Base de datos falsa CON transacciones ─────────────────────────────────
//
// Los fakes de internal/visitas/app no sirven aquí: corren la transacción en
// línea, sin aislamiento ni rollback, y la simulación necesita las tres cosas
// que hacen posibles los defectos de H11 (E-VIS-004):
//
//   - aislamiento READ COMMITTED: fuera de la transacción solo se ve lo
//     confirmado; dentro, lo confirmado más lo propio;
//   - candados por PK con espera (Firebird WAIT, transaction.go:67): un INSERT
//     sobre una PK que otra transacción tiene sin confirmar espera a que esa
//     transacción termine; si confirmó, da duplicado; si revirtió, sigue;
//   - rollback real y commit con falla inyectada (fallido o ambiguo).
//
// Un candado se suelta cuando termina la PETICIÓN dueña, no al terminar su
// transacción. Eso serializa la simulación (la limpieza de A corre entera antes
// de que B despierte) y no cambia ningún resultado de H11: B ya escribió su
// blob antes de bloquearse, que es lo que el orden (c) necesita.

// filaVisita es una fila confirmada de MSP_VISITAS.
type filaVisita struct {
	params domain.RehydrateVisitaParams
}

// filaImagen es una fila de MSP_VISITAS_IMAGENES.
type filaImagen struct {
	visitaID uuid.UUID
	id       uuid.UUID
	key      string
	mime     string
	size     int64
}

func (f filaImagen) aDominio() *domain.Imagen {
	return domain.HydrateImagen(domain.HydrateImagenParams{
		ID:        f.id,
		Storage:   domain.HydrateImagenStorage(domain.StorageKindFilesystem, f.key),
		Mime:      f.mime,
		SizeBytes: f.size,
	})
}

func (f filaVisita) aDominio() *domain.Visita { return domain.RehydrateVisita(f.params) }

// modoCommit es la falla inyectada al confirmar.
type modoCommit int

const (
	commitNormal  modoCommit = iota
	commitFallido            // revierte y devuelve error
	commitAmbiguo            // confirma y devuelve error (la red a Firebird se cae tras el COMMIT)
	// commitTardio devuelve error SIN que las filas se vean todavía, y las
	// confirma cuando el servidor termina la petición: el COMMIT que llega
	// 2 s tarde que MIDIÓ la compuerta antes de E-VIS-030. Solo forzado
	// ("commit_ambiguo:tardio"), para no cambiar el sorteo de las semillas.
	commitTardio
)

// txFalsa son las escrituras sin confirmar de una transacción.
type txFalsa struct {
	dueno    *peticionSim
	visitas  map[uuid.UUID]filaVisita
	imagenes []filaImagen // inserts y reemplazos, en orden; el último gana por id
}

type ctxTxClave struct{}

// aviso dice que la petición esperando quedó bloqueada por un candado de dueno.
type aviso struct {
	esperando *peticionSim
	dueno     *peticionSim
}

// baseFalsa implementa outbound.VisitasRepo, outbound.VisitasImagenesRepo y
// app.TxRunner sobre memoria.
type baseFalsa struct {
	mu   sync.Mutex
	cond *sync.Cond
	gen  int

	visitas  map[uuid.UUID]filaVisita
	imagenes map[uuid.UUID]filaImagen // por id de imagen
	candados map[string]*peticionSim

	// bloqueos recibe un aviso cada vez que una petición se bloquea en un
	// candado; el mundo lo usa para resolver a la petición retenida dueña.
	bloqueos chan aviso
}

func nuevaBaseFalsa() *baseFalsa {
	b := &baseFalsa{
		visitas:  map[uuid.UUID]filaVisita{},
		imagenes: map[uuid.UUID]filaImagen{},
		candados: map[string]*peticionSim{},
		bloqueos: make(chan aviso, 8),
	}
	b.cond = sync.NewCond(&b.mu)
	return b
}

var (
	errCommitFallido = errors.New("sim: commit fallido")
	// errCommitAmbiguo tiene la forma que MIDIÓ la compuerta en Firebird real
	// (`firebird: commit: EOF`, Is(io.EOF)=true): así la simulación también
	// mata a quien trate un EOF del commit como error de fn (E-VIS-030).
	errCommitAmbiguo = fmt.Errorf("sim: commit ambiguo (confirmó, pero el cliente recibió error): %w", io.EOF)
	errFKVisita      = errors.New("sim: FK_MSP_VISITAS_IMG_VISITA, la visita no existe")
)

func txDe(ctx context.Context) *txFalsa {
	tx, _ := ctx.Value(ctxTxClave{}).(*txFalsa)
	return tx
}

// RunInTx implementa app.TxRunner. Los ganchos de la petición (retención,
// modo de commit, archivo que desaparece) se leen del contexto.
func (b *baseFalsa) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	p := peticionDe(ctx)
	if p != nil {
		if err := p.punto(ctx, puntoAntesDeTx); err != nil {
			return err
		}
	}
	tx := &txFalsa{dueno: p, visitas: map[uuid.UUID]filaVisita{}}
	if err := fn(context.WithValue(ctx, ctxTxClave{}, tx)); err != nil {
		return err // rollback: lo escrito se descarta con tx
	}
	if p != nil {
		if err := p.punto(ctx, puntoEnTx); err != nil {
			return err
		}
	}
	modo := commitNormal
	if p != nil {
		modo = p.commit
	}
	switch modo {
	case commitFallido:
		return errCommitFallido
	case commitTardio:
		p.tardia = tx // lo aplica aplicarTardia al terminar la petición
		return errCommitAmbiguo
	case commitNormal, commitAmbiguo:
	}
	b.mu.Lock()
	maps.Copy(b.visitas, tx.visitas)
	for _, f := range tx.imagenes {
		b.imagenes[f.id] = f
	}
	b.mu.Unlock()
	if p != nil && p.alConfirmar != nil {
		p.alConfirmar()
	}
	if p != nil {
		if err := p.punto(ctx, puntoTrasCommit); err != nil {
			return err
		}
	}
	if modo == commitAmbiguo {
		return errCommitAmbiguo
	}
	return nil
}

// aplicarTardia confirma la transacción de p que devolvió error con
// commitTardio: las filas aparecen DESPUÉS de que el servicio respondió (y de
// que corrió su limpieza). E-VIS-030.
func (b *baseFalsa) aplicarTardia(p *peticionSim) {
	if p == nil || p.tardia == nil {
		return
	}
	b.mu.Lock()
	maps.Copy(b.visitas, p.tardia.visitas)
	for _, f := range p.tardia.imagenes {
		b.imagenes[f.id] = f
	}
	b.mu.Unlock()
	p.tardia = nil
}

// candado toma la PK k para la petición dueña de ctx, esperando si otra
// petición la tiene. Se llama con b.mu tomado; puede soltarlo mientras espera.
func (b *baseFalsa) candado(ctx context.Context, k string) {
	p := peticionDe(ctx)
	avisado := false
	for {
		dueno := b.candados[k]
		if dueno == nil || dueno == p {
			b.candados[k] = p
			return
		}
		gen := b.gen
		if !avisado {
			avisado = true
			b.mu.Unlock()
			b.bloqueos <- aviso{esperando: p, dueno: dueno}
			b.mu.Lock()
		}
		if b.gen == gen {
			b.cond.Wait()
		}
	}
}

// liberar suelta los candados de p. La llama el servidor al terminar p.
func (b *baseFalsa) liberar(p *peticionSim) {
	b.mu.Lock()
	for k, d := range b.candados {
		if d == p {
			delete(b.candados, k)
		}
	}
	b.gen++
	b.mu.Unlock()
	b.cond.Broadcast()
}

// ── outbound.VisitasRepo ──

func (b *baseFalsa) Insert(ctx context.Context, v *domain.Visita) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx := txDe(ctx)
	if tx != nil {
		b.candado(ctx, "v:"+v.ID().String())
	}
	if _, ok := b.visitas[v.ID()]; ok {
		return domain.ErrVisitaYaExiste
	}
	fila := filaVisita{params: paramsDe(v)}
	if tx != nil {
		if _, ok := tx.visitas[v.ID()]; ok {
			return domain.ErrVisitaYaExiste
		}
		tx.visitas[v.ID()] = fila
		return nil
	}
	// Camino JSON sin transacción: el INSERT es su propio commit.
	p := peticionDe(ctx)
	modo := commitNormal
	if p != nil {
		modo = p.commit
	}
	if modo == commitFallido {
		return errCommitFallido
	}
	b.visitas[v.ID()] = fila
	if modo == commitAmbiguo {
		return errCommitAmbiguo
	}
	return nil
}

func paramsDe(v *domain.Visita) domain.RehydrateVisitaParams {
	return domain.RehydrateVisitaParams{
		ID: v.ID(), Cobrador: v.Cobrador(), CobradorID: v.CobradorID(), Fecha: v.Fecha(),
		FormaCobroID: v.FormaCobroID(), Lat: v.Lat(), Lng: v.Lng(), Nota: v.Nota(),
		TipoVisita: string(v.TipoVisita()), ZonaClienteID: v.ZonaClienteID(), ClienteID: v.ClienteID(),
		ImpteDoctoCCID: v.ImpteDoctoCCID(),
	}
}

func (b *baseFalsa) FindByID(ctx context.Context, id uuid.UUID) (*domain.Visita, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if tx := txDe(ctx); tx != nil {
		if f, ok := tx.visitas[id]; ok {
			return f.aDominio(), nil
		}
	}
	if f, ok := b.visitas[id]; ok {
		return f.aDominio(), nil
	}
	return nil, domain.ErrVisitaNoEncontrada
}

func (b *baseFalsa) FindExistingIDs(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := b.visitas[id]; ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// RellenarCompromiso is the contract-3 fill (spec §5.2.3). This fake never
// receives compromiso blocks (the simulation gains compromisos in P2 Task 12), so it fails
// loudly instead of pretending to have filled something.
func (*baseFalsa) RellenarCompromiso(context.Context, uuid.UUID, *domain.Promesa, *domain.Cita) (int64, error) {
	return 0, errors.New("RellenarCompromiso no se usa en esta prueba")
}

// ── outbound.VisitasImagenesRepo ──

// vista devuelve las filas de imagen de visitaID visibles para ctx. Con b.mu.
func (b *baseFalsa) vista(ctx context.Context, visitaID uuid.UUID) []filaImagen {
	porID := map[uuid.UUID]filaImagen{}
	for id, f := range b.imagenes {
		if f.visitaID == visitaID {
			porID[id] = f
		}
	}
	if tx := txDe(ctx); tx != nil {
		for _, f := range tx.imagenes {
			if f.visitaID == visitaID {
				porID[f.id] = f
			}
		}
	}
	out := slices.Collect(maps.Values(porID))
	slices.SortFunc(out, func(a, c filaImagen) int { return strings.Compare(a.id.String(), c.id.String()) })
	return out
}

func (b *baseFalsa) InsertImagen(ctx context.Context, visitaID uuid.UUID, img *domain.Imagen) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx := txDe(ctx)
	if tx == nil {
		return errSinTx
	}
	b.candado(ctx, "i:"+img.ID().String())
	if _, ok := b.imagenes[img.ID()]; ok {
		return domain.ErrImagenYaExiste
	}
	for _, f := range tx.imagenes {
		if f.id == img.ID() {
			return domain.ErrImagenYaExiste
		}
	}
	_, enBase := b.visitas[visitaID]
	_, enTx := tx.visitas[visitaID]
	if !enBase && !enTx {
		return errFKVisita
	}
	tx.imagenes = append(tx.imagenes, filaImagen{
		visitaID: visitaID, id: img.ID(), key: img.Storage().Key(), mime: img.Mime(), size: img.SizeBytes(),
	})
	return nil
}

var errSinTx = errors.New("sim: InsertImagen fuera de transacción")

func (b *baseFalsa) FindImagenIDs(ctx context.Context, visitaID uuid.UUID) ([]uuid.UUID, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	filas := b.vista(ctx, visitaID)
	out := make([]uuid.UUID, 0, len(filas))
	for _, f := range filas {
		out = append(out, f.id)
	}
	return out, nil
}

func (b *baseFalsa) ReemplazarStorageImagen(
	ctx context.Context, visitaID uuid.UUID, img *domain.Imagen, claveAnterior string,
) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	tx := txDe(ctx)
	if tx == nil {
		return errSinTx
	}
	b.candado(ctx, "i:"+img.ID().String())
	for _, f := range b.vista(ctx, visitaID) {
		if f.id == img.ID() && f.key == claveAnterior {
			tx.imagenes = append(tx.imagenes, filaImagen{
				visitaID: visitaID, id: img.ID(), key: img.Storage().Key(), mime: img.Mime(), size: img.SizeBytes(),
			})
			return nil
		}
	}
	return domain.ErrImagenStorageCambiado
}

func (b *baseFalsa) ListImagenes(ctx context.Context, visitaID uuid.UUID) ([]*domain.Imagen, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	filas := b.vista(ctx, visitaID)
	out := make([]*domain.Imagen, 0, len(filas))
	for _, f := range filas {
		out = append(out, f.aDominio())
	}
	return out, nil
}

func (b *baseFalsa) FindImagenDeVisita(ctx context.Context, visitaID, imagenID uuid.UUID) (*domain.Imagen, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, f := range b.vista(ctx, visitaID) {
		if f.id == imagenID {
			return f.aDominio(), nil
		}
	}
	return nil, domain.ErrImagenNoEncontrada
}

// ─── Disco falso ───────────────────────────────────────────────────────────

// discoFalso implementa outbound.StorageProvider en memoria. Store
// sobrescribe la clave, como el FilesystemProvider real.
type discoFalso struct {
	mu    sync.Mutex
	blobs map[string][]byte
}

func nuevoDiscoFalso() *discoFalso { return &discoFalso{blobs: map[string][]byte{}} }

var errBlobNoEncontrado = errors.New("sim: blob no encontrado")

func (d *discoFalso) Store(ctx context.Context, key, _ string, _ int64, body io.Reader) error {
	if p := peticionDe(ctx); p != nil {
		if err := p.alGuardarBlob(); err != nil {
			return err
		}
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.blobs[key] = data
	if p := peticionDe(ctx); p != nil {
		p.anotarClave(key)
	}
	return nil
}

func (d *discoFalso) Get(_ context.Context, key string) (outbound.StorageObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	data, ok := d.blobs[key]
	if !ok {
		return outbound.StorageObject{}, errBlobNoEncontrado
	}
	return outbound.StorageObject{Body: io.NopCloser(bytes.NewReader(data)), SizeBytes: int64(len(data))}, nil
}

func (d *discoFalso) Delete(_ context.Context, key string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.blobs, key)
	return nil
}

func (d *discoFalso) Exists(_ context.Context, key string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.blobs[key]
	return ok, nil
}

// borrar quita una clave por fuera del servidor (falla "el archivo desaparece").
func (d *discoFalso) borrar(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.blobs, key)
}

// FindByIDs (E-VIS-050) se arma sobre FindByID de este mismo fake: los que
// existen, una vez cada uno.
func (b *baseFalsa) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	out := []*domain.Visita{}
	vistos := map[uuid.UUID]bool{}
	for _, id := range ids {
		if vistos[id] {
			continue
		}
		vistos[id] = true
		v, err := b.FindByID(ctx, id)
		if errors.Is(err, domain.ErrVisitaNoEncontrada) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ListImagenesDeVisitas (E-VIS-050) se arma sobre ListImagenes de este mismo
// fake; una visita sin fotos no aparece en el mapa.
func (b *baseFalsa) ListImagenesDeVisitas(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error) {
	out := map[uuid.UUID][]*domain.Imagen{}
	for _, id := range ids {
		imgs, err := b.ListImagenes(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(imgs) > 0 {
			out[id] = imgs
		}
	}
	return out, nil
}

// AplicarUbicacion is not exercised through this fake.
func (b *baseFalsa) AplicarUbicacion(context.Context, uuid.UUID, float64, float64) (bool, error) {
	return false, nil
}
