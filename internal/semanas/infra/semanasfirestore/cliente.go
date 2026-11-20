//nolint:misspell // vocabulario en español por convención del proyecto.
package semanasfirestore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

const (
	// coleccionUsuarios es la colección de perfiles, con el FIREBASE_UID como id.
	coleccionUsuarios = "users"
	// campoFecha es el campo que el historial vigila.
	campoFecha = "FECHA_CARGA_INICIAL"
)

var errFlujoTerminado = errors.New("semanasfirestore: el flujo de users terminó")

var _ outbound.UsuariosFirestore = (*Cliente)(nil)

// Cliente lee la colección `users`. Sólo lectura.
type Cliente struct {
	fs *firestore.Client
}

// Abrir crea el cliente de Firestore para el proyecto dado. Aplica la guardia
// de la fase 1 ANTES de abrir nada: contra producción devuelve
// outbound.ErrProyectoProduccionVedado sin crear ninguna conexión.
func Abrir(ctx context.Context, proyecto string, opts ...option.ClientOption) (*Cliente, error) {
	return AbrirConOpciones(ctx, proyecto, nil, opts...)
}

// AbrirConOpciones es Abrir con las opciones de la guardia (p. ej.
// outbound.PermitirProduccion()). El cliente sigue siendo de sólo lectura.
func AbrirConOpciones(ctx context.Context, proyecto string, guardia []outbound.OpcionProyecto, opts ...option.ClientOption) (*Cliente, error) {
	if err := outbound.ValidarProyectoFirestore(proyecto, guardia...); err != nil {
		return nil, err
	}
	fs, err := firestore.NewClient(ctx, proyecto, opts...)
	if err != nil {
		return nil, fmt.Errorf("semanasfirestore: no se pudo abrir firestore: %w", err)
	}
	return &Cliente{fs: fs}, nil
}

// Cerrar libera el cliente.
func (c *Cliente) Cerrar() error { return c.fs.Close() }

// Listar lee todos los documentos de `users`.
func (c *Cliente) Listar(ctx context.Context) ([]outbound.UsuarioFirestore, error) {
	docs, err := c.fs.Collection(coleccionUsuarios).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("semanasfirestore: no se pudo leer users: %w", err)
	}
	out := make([]outbound.UsuarioFirestore, 0, len(docs))
	for _, d := range docs {
		out = append(out, aUsuario(d.Ref.ID, d.Data(), d.UpdateTime))
	}
	return out, nil
}

// Escuchar entrega los cambios de `users` en vivo hasta que ctx se cancela o
// el flujo se cae.
func (c *Cliente) Escuchar(ctx context.Context, alCambiar func(outbound.CambioUsuario)) error {
	it := c.fs.Collection(coleccionUsuarios).Snapshots(ctx)
	defer it.Stop()
	primera := true
	for {
		snap, err := it.Next()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, iterator.Done) {
				return errFlujoTerminado
			}
			return fmt.Errorf("semanasfirestore: el flujo de users falló: %w", err)
		}
		for _, ch := range snap.Changes {
			alCambiar(outbound.CambioUsuario{
				Usuario:   aUsuario(ch.Doc.Ref.ID, ch.Doc.Data(), ch.Doc.UpdateTime),
				Eliminado: ch.Kind == firestore.DocumentRemoved,
				Inicial:   primera,
			})
		}
		primera = false
	}
}

// aUsuario traduce un documento a la foto reducida. Defensivo: nunca falla.
func aUsuario(uid string, data map[string]any, actualizadoEn time.Time) outbound.UsuarioFirestore {
	u := outbound.UsuarioFirestore{UID: uid, ActualizadoEn: actualizadoEn.UTC()}
	raw, existe := data[campoFecha]
	if !existe || raw == nil {
		return u
	}
	if t, ok := raw.(time.Time); ok {
		t = t.UTC()
		u.Fecha = &t
		return u
	}
	u.Ilegible = true
	return u
}
