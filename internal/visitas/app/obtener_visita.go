package app

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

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

// ObtenerVisitaConImagenIDs es la prueba de EXISTENCIA COMPLETA que usa el
// teléfono para soltar una visita (spec visitas §4.2-3, §4.3-4): la visita y
// los ids de las fotos que MSP_VISITAS_IMAGENES tiene confirmadas. Un 200 sin
// una foto que el teléfono tiene pendiente NO cuenta como entregada.
//
// Un falso positivo aquí pierde datos, así que:
//   - los ids salen de la tabla (FindImagenIDs), nunca del cuerpo pedido ni
//     de un caché; una fila sólo existe tras el commit atómico de
//     RegistrarVisitaConImagenes, que guarda el blob antes de insertarla;
//   - si la lectura de fotos falla se devuelve el error, nunca la visita con
//     una lista vacía que el teléfono leería como "no hay fotos";
//   - sin WithImagenes no hay forma de saberlo: error interno (después de
//     buscar la visita, para que una inexistente siga siendo 404);
//   - la lista vuelve ordenada por texto (comparación estable en el teléfono)
//     y nunca nil, para que el JSON diga `[]` y no `null`.
//
// LÍMITE, dicho en voz alta: imagen_ids prueba la FILA confirmada en
// MSP_VISITAS_IMAGENES, no el ARCHIVO en disco. Este método no abre ningún
// blob. Mientras la clave del blob sea determinista
// (visitas/<visita_id>/<imagen_id><ext>), el archivo puede borrarse DESPUÉS
// del commit: la limpieza de un intento concurrente fallido borra la misma
// clave que usó el intento que sí confirmó (E-VIS-004, H11), y en
// internal/ventas/infra/storage/filesystem.go:121-126 un `.meta` que falla en
// un segundo intento hace os.Remove del archivo destino que el primero ya
// había dejado. Por eso ningún teléfono debe soltar visitas con este campo
// hasta que la Tarea 4 (clave con nonce por intento) esté en el mismo binario
// de servidor y E-VIS-008 esté medido en producción.
func (s *Service) ObtenerVisitaConImagenIDs(ctx context.Context, id uuid.UUID) (*domain.Visita, []uuid.UUID, error) {
	v, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if s.imagenes == nil {
		return nil, nil, errLecturaImagenesSinConfigurar
	}
	ids, err := s.imagenes.FindImagenIDs(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	out := make([]uuid.UUID, 0, len(ids))
	out = append(out, ids...)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return v, out, nil
}
