package db

import (
	sqlc "RATAC/DB/sqlc"
	"RATAC/domain"
	"context"
	"errors"
	"log"
	"math/rand"
	"time"

	"github.com/lib/pq"
)

type HistorialRepository struct {
	queries *sqlc.Queries
}

func NewHistorialRepository(queries *sqlc.Queries) *HistorialRepository {
	return &HistorialRepository{ queries: queries }
}

const (
    historialTimeoutPorIntento = 30 * time.Second
    historialMaxIntentos       = 4
    historialBackoffBase       = 500 * time.Millisecond
    historialBackoffMax        = 8 * time.Second
)

func (r *HistorialRepository) RegistrarConReintentos(h domain.Historial, op func(ctx context.Context, h domain.Historial)error) {
    for intento := 1; intento <= historialMaxIntentos; intento++ {
        err := r.registrarUnaVez(h, op)
        if err == nil {
            return
        }
        if !errorReintentable(err) {
            log.Printf("[historial] error no reintentable (recurso=%s op=%s): %v",
                h.Recurso, h.Operacion, err)
            return
        }
        if intento == historialMaxIntentos {
            log.Printf("[historial] agotados %d intentos (recurso=%s op=%s): %v",
                historialMaxIntentos, h.Recurso, h.Operacion, err)
            return
        }
        espera := backoffHistorial(intento)
        log.Printf("[historial] intento %d/%d falló (%v); reintento en %s",
            intento, historialMaxIntentos, err, espera)
        time.Sleep(espera)
    }
}

func (r *HistorialRepository) registrarUnaVez(h domain.Historial, op func(ctx context.Context, h domain.Historial)error) error {
    ctx, cancel := context.WithTimeout(context.Background(), historialTimeoutPorIntento)
    defer cancel()
    return op(ctx, h)
}

func backoffHistorial(intento int) time.Duration {
    d := historialBackoffBase << (intento - 1) // 500ms, 1s, 2s, 4s...
    if d > historialBackoffMax {
        d = historialBackoffMax
    }
    jitter := time.Duration(rand.Int63n(int64(d / 2))) // +0..50%
    return d + jitter
}

func errorReintentable(err error) bool {
    if errors.Is(err, context.DeadlineExceeded) {
        return true // DB lenta: el timeout por intento venció
    }
    var pqErr *pq.Error
    if errors.As(err, &pqErr) {
        switch pqErr.Code.Class() {
        case "08", // connection exception
            "40", // transaction rollback (deadlock, serialization)
            "53", // insufficient resources (too many connections, out of memory)
            "57": // operator intervention (shutdown)
            return true
        }
        return false // 22xxx enum inválido, 23xxx unique/fk/not-null, 42xxx, etc.
    }
    return true // errores de red/driver no tipados: asumimos transitorio
}
func (r *HistorialRepository) RegistrarMovimiento(h domain.Historial) {
	r.RegistrarConReintentos(h, r.SetContextoYRegistrar)
}

func (r *HistorialRepository) SetContextoYRegistrar(ctx context.Context, h domain.Historial) error {
	return r.queries.RegistrarMovimiento(ctx, sqlc.RegistrarMovimientoParams{
		Recurso: h.Recurso,
		Operacion: h.Operacion,
		Protocolo: SetvalueOrNull(h.Protocolo),
		EmailLab: *h.Email_Lab,
	})
}

func (r *HistorialRepository) GetRegistros(ctx context.Context, offset uint16) ([]domain.Historial, error) {
	var historial []domain.Historial
	registros, err := r.queries.GetHistorial(ctx, sqlc.GetHistorialParams{Limit: int32(domain.LIMIT_HISTORIAL), Offset: int32(offset)})
	if err != nil {
		return nil, err
	}
	for _, reg := range registros {
		historial = append(historial, domain.Historial{
			Recurso: reg.Recurso,
			Protocolo: getValueOrNil(reg.Protocolo),
			Operacion: reg.Operacion,
			Email_Lab: &reg.EmailLab,
			Modificacion: reg.FechaModificacion.Time,
		})
	}
	return historial, nil
}
