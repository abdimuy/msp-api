package app

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ObtenerVisita loads a Visita by its UUID. Returns
// domain.ErrVisitaNoEncontrada when no MSP_VISITAS row matches.
//
// This is the READ path, and it is deliberately permissive about
// TipoVisita: the repo rehydrates whatever the row holds without checking it
// against the closed catalogue (see domain.RehydrateVisita). MSP_VISITAS
// carries 226k legacy rows written before the catalogue existed — some hold
// retired literals, 200 hold the empty string — and every one of them must
// be readable. Validation belongs to RegistrarVisita, the write path.
func (s *Service) ObtenerVisita(ctx context.Context, id uuid.UUID) (*domain.Visita, error) {
	return s.repo.FindByID(ctx, id)
}

// errClaveImagenInsegura: una fila de MSP_VISITAS_IMAGENES trae una clave que
// no debe llegar al disco. No se puede verificar la foto, así que es un error,
// nunca una lista corta.
var errClaveImagenInsegura = apperror.NewInternal(
	"visita_imagen_clave_insegura", "la clave de almacenamiento de una imagen es inválida",
)

// ObtenerVisitaConImagenIDs es la prueba de EXISTENCIA COMPLETA que usa el
// teléfono para soltar una visita (spec visitas §4.2-3, §4.3-4): la visita y
// los ids de sus fotos que están confirmadas en MSP_VISITAS_IMAGENES Y cuyo
// archivo está en disco en el instante del GET (E-VIS-022). Un 200 sin una
// foto que el teléfono tiene pendiente NO cuenta como entregada.
//
// Un falso positivo aquí pierde datos, así que:
//   - las fotos salen de la tabla (ListImagenes), nunca del cuerpo pedido ni
//     de un caché;
//   - cada clave se valida (domain.IsSafeStorageKey) y luego se verifica en
//     disco (StorageProvider.Exists). Una fila sin archivo NO se lista y se
//     registra en warn con visita_id e imagen_id (nada personal);
//   - si falla la lectura de fotos, o el disco falla por algo distinto de
//     "no existe", o la clave es insegura, se devuelve el error (5xx), nunca
//     una lista corta: un error de disco no debe parecer "falta la foto";
//   - sin WithImagenes no hay forma de saberlo: error interno (después de
//     buscar la visita, para que una inexistente siga siendo 404);
//   - la lista vuelve ordenada por texto (comparación estable en el teléfono)
//     y nunca nil, para que el JSON diga `[]` y no `null`.
//
// LÍMITE, dicho en voz alta: imagen_ids prueba la FILA y el ARCHIVO en el
// instante del GET, no después. Con la clave determinista de antes
// (visitas/<visita_id>/<imagen_id><ext>) el archivo podía borrarse DESPUÉS de
// este GET: la limpieza de un intento concurrente fallido, o el os.Remove de
// un `.meta` fallido (internal/ventas/infra/storage/filesystem.go:121-126),
// alcanzaba la clave del intento que sí confirmó (E-VIS-004, H11). La Tarea 4
// lo cierra con una clave por intento (nonce) y con la reparación en el
// reenvío: una foto con fila y sin archivo se repone. Ningún teléfono debe
// soltar visitas con este campo hasta que la Tarea 4 esté en el mismo binario
// de servidor y E-VIS-008 esté medido en producción.
//
// Una foto con fila y sin archivo NO se repara reenviándola, y eso PIERDE la
// foto (MEDIDO por el revisor independiente, 2026-10-17, Firebird dev): el
// mismo POST contesta 201 con el mismo id en replay, porque planImagenes
// compara por imagen_id, la ve adjunta y no reescribe el blob; el archivo
// sigue faltando y este GET sigue sin listarla. Pero el teléfono v3 suelta la
// visita con un 2xx que trae el mismo id (spec §4.2-2), así que la foto se
// pierde. Este GET sólo evita que se suelte POR EXISTENCIA; el replay del
// POST la suelta de todos modos. El arreglo va con la Tarea 4, en
// registrar_visita_con_imagenes.go.
func (s *Service) ObtenerVisitaConImagenIDs(ctx context.Context, id uuid.UUID) (*domain.Visita, []uuid.UUID, error) {
	v, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if s.imagenes == nil || s.storage == nil {
		return nil, nil, errLecturaImagenesSinConfigurar
	}
	imgs, err := s.imagenes.ListImagenes(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	out, err := s.imagenIDsConArchivo(ctx, id, imgs)
	if err != nil {
		return nil, nil, err
	}
	return v, out, nil
}

// imagenIDsConArchivo es la regla de qué fotos de una visita se anuncian
// (E-VIS-022): solo las de clave segura cuyo archivo está en disco, ordenadas
// como texto. La comparten GET /visitas/{id} y by-ids?detalle=1, para que las
// dos lecturas no puedan derivar (E-VIS-050).
func (s *Service) imagenIDsConArchivo(ctx context.Context, id uuid.UUID, imgs []*domain.Imagen) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(imgs))
	for _, img := range imgs {
		key := img.Storage().Key()
		if !domain.IsSafeStorageKey(key) {
			return nil, errClaveImagenInsegura.WithField("imagen_id", img.ID().String())
		}
		ok, err := s.storage.Exists(ctx, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			s.logger().WarnContext(ctx, "visitas.imagen_sin_archivo",
				slog.String("visita_id", id.String()),
				slog.String("imagen_id", img.ID().String()))
			continue
		}
		out = append(out, img.ID())
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out, nil
}
