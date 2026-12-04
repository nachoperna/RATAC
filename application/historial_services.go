package application

import (
	"RATAC/domain"
	"context"
	"time"
)

type HistorialService struct {
	historialRepo domain.HistorialRepository
}

var historialService *HistorialService

func NewHistorialService(historialRepo domain.HistorialRepository) {
	historialService = &HistorialService{ historialRepo: historialRepo, }
}

func RenovarCtx(ctx context.Context) context.Context {
	ctx_nuevo, cancel := context.WithTimeout(
		context.WithoutCancel(ctx), 5*time.Second,
	)
	defer cancel()
	return ctx_nuevo
}

func RegistrarNuevaSesion(email string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.NuevaSesion(email))
}

func RegistrarNuevoLaboratorio(email string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.NuevoLaboratorio(email))
}

func RegistrarBajaLaboratorio(email string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.BajaLaboratorio(email))
}

func RegistrarSolicitudRechazada(email string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.SolicitudRechazada(email))
}

func RegistrarAltaDiagnostico(email, protocolo string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.AltaDiagnostico(email, protocolo))
}

func RegistrarBajaDiagnostico(email, protocolo string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.BajaDiagnostico(email, protocolo))
}

func RegistrarEdicionDiagnostico(email, protocolo string)  {
	historialService.historialRepo.RegistrarMovimiento(domain.EdicionDiagnostico(email, protocolo))
}

func GetRegistros(ctx context.Context, es_admin bool, offset uint16) ([]domain.Historial, error){
	if es_admin {
		return historialService.historialRepo.GetRegistros(ctx, offset)
	}
	return nil, nil
}
