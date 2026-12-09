package domain

import (
	"bytes"
	"context"
)

type Solicitud struct {
	Email string
	Nombre string 
	Ciudad string
	Fecha string
	Veterinarios []Veterinarios
}

type Veterinarios struct {
	Matricula int32
	Nombre string
}

const (
	SIN_DIAGNOSTICO = "No hay diagnósticos cargados por el momento"
	SIN_SOLICITUDES = "No hay solicitudes por el momento"
	SIN_HISTORIAL = "No hay registros de movimientos por el momento"
	RUTA_PATOLOGIAS    = "Datos_categoria/diagnosticos.csv"
	RUTA_ORGANOS_MACRO = "Datos_categoria/tumor_localizacion_piel.txt"
	RUTA_ORGANOS_MICRO = "Datos_categoria/tumor_localizacion_organo.txt"
)

type AdminRepository interface{
	MapeoDocumento(contenido bytes.Buffer) (*Paciente, []string, []string, []string, error)
	PacienteYaRegistrado(ctx context.Context, protocolo string) bool
	GetUltimosDiagnosticosCargados(ctx context.Context, offset int16, token string, byNombre, byProtocolo bool, parametro string) ([]Paciente, int32, error)
	GetSolicitudes(ctx context.Context, offset uint8) ([]Solicitud, error)
	SolicitudAprobada (ctx context.Context, email string) (string, string, error)
	SolicitudRechazada (ctx context.Context, email string) (string, error)
	GetRol (ctx context.Context, email, token string) (string, error)
	GetNombreLab (ctx context.Context, email, token string) (string, error)
}
