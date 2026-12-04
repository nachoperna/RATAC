package domain

import (
	"context"
	"time"
)

type Historial struct {
	Recurso string
	Protocolo *string
	Operacion string
	Email_Lab *string
	Modificacion time.Time
}

const (
	RecursoPaciente string = "Paciente"
	RecursoDescripcion string = "Descripción microscópica"
	RecursoImagen string = "Imagen"
	RecursoUsuario string = "Usuario"
	RecursoSesion string = "Sesión"
	RecursoLaboratorio string = "Laboratorio"
	RecursoSolicitud string = "Solicitud"
)

const (
	OpInsercion string = "Insercion"
	OpEdicion string = "Edicion"
	OpBorrado string = "Borrado"
	OpAlta string = "Alta"
	OpBaja string = "Baja"
	OpRechazo string = "Rechazo"
)

const LIMIT_HISTORIAL uint16 = 15

func NuevaSesion(email string) Historial {
	return Historial{
		Recurso:   RecursoSesion,
		Operacion: OpAlta,
		Email_Lab: &email,
	}
}

func NuevoLaboratorio(email string) Historial {
	return Historial{
		Recurso:   RecursoLaboratorio,
		Operacion: OpAlta,
		Email_Lab: &email,
	}
}

func BajaLaboratorio(email string) Historial {
	return Historial{
		Recurso:   RecursoLaboratorio,
		Operacion: OpBaja,
		Email_Lab: &email,
	}
}

func SolicitudRechazada(email string) Historial {
	return Historial{
		Recurso:   RecursoSolicitud,
		Operacion: OpRechazo,
		Email_Lab: &email,
	}
}

func AltaDiagnostico(email, protocolo string) Historial {
	return Historial{
		Recurso:   RecursoPaciente,
		Protocolo: &protocolo,
		Operacion: OpInsercion,
		Email_Lab: &email,
	}
}

func BajaDiagnostico(email, protocolo string) Historial {
	return Historial{
		Recurso:   RecursoPaciente,
		Protocolo: &protocolo,
		Operacion: OpBaja,
		Email_Lab: &email,
	}
}

func EdicionDiagnostico(email, protocolo string) Historial {
	return Historial{
		Recurso:   RecursoPaciente,
		Protocolo: &protocolo,
		Operacion: OpEdicion,
		Email_Lab: &email,
	}
}

type HistorialRepository interface {
	RegistrarMovimiento(h Historial)
	GetRegistros(ctx context.Context, offset uint16) ([]Historial, error)
}
