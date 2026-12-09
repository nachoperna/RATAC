package db

import (
	sqlc "RATAC/DB/sqlc"
	"RATAC/domain"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
)

type AdminRepository struct {
	queries *sqlc.Queries
}

func NewAdminRepository(queries *sqlc.Queries) *AdminRepository {
	return &AdminRepository { queries: queries }
}

func (r *AdminRepository) MapeoDocumento(contenido bytes.Buffer) (*domain.Paciente, []string, []string, []string, error) {
	var paciente domain.Paciente
	decoder := json.NewDecoder(&contenido)
	decoder.Decode(&paciente)
	var patologias, organos_macro, organos_micro []string
	decoder.Decode(&patologias)
	decoder.Decode(&organos_macro)
	decoder.Decode(&organos_micro)
	return &paciente, patologias, organos_macro, organos_micro, nil
}

func (r *AdminRepository) PacienteYaRegistrado(ctx context.Context, protocolo string) bool {
	_, err := r.queries.GetPaciente(ctx, protocolo)
	if err == sql.ErrNoRows{
		return false
	}
	return true
}

func (r *AdminRepository) GetUltimosDiagnosticosCargados(ctx context.Context, offset int16, token string, byNombre, byProtocolo bool, parametro string) ([]domain.Paciente, int32, error) {
	var filas []sqlc.ListPacientesByLabRow
	var err error
	if byNombre {
		pacientes_rows, err := r.queries.ListPacientesByLabYNombre(ctx, sqlc.ListPacientesByLabYNombreParams{
			Offset: int32(offset),
			Token: token,
			Column3: sql.NullString{Valid: true, String: parametro},
		})
		if err != nil {
			return nil, 0, err
		}
		filas = make([]sqlc.ListPacientesByLabRow, len(pacientes_rows))
		for i := range pacientes_rows {
			filas[i] = sqlc.ListPacientesByLabRow(pacientes_rows[i])
		}
	} else if byProtocolo {
		pacientes_rows, err := r.queries.ListPacientesByLabYProtocolo(ctx, sqlc.ListPacientesByLabYProtocoloParams{
			Offset: int32(offset),
			Token: token,
			Column3: sql.NullString{Valid: true, String: parametro},
		})
		if err != nil {
			return nil, 0, err
		}
		filas = make([]sqlc.ListPacientesByLabRow, len(pacientes_rows))
		for i := range pacientes_rows {
			filas[i] = sqlc.ListPacientesByLabRow(pacientes_rows[i])
		}
	} else {
		pacientes_rows, err := r.queries.ListPacientesByLab(ctx, sqlc.ListPacientesByLabParams{
			Offset: int32(offset),
			Token: token,
		})
		if err != nil {
			return nil, 0, err
		}
		filas = pacientes_rows
	}
	if err != nil {
		return nil, 0, err
	}
	var pacientes []domain.Paciente
	var total int32 = 0
	if len(filas) > 0 {
		total = int32(filas[0].Total)
	}
	for _, p := range filas {
		paciente := pacienteByLabORM(p)
		pacientes = append(pacientes, paciente)
	}
	return pacientes, total, nil
}

func (r *AdminRepository) GetSolicitudes(ctx context.Context, offset uint8) ([]domain.Solicitud, error) {
	var arr_solicitudes []domain.Solicitud
	solicitudes, err := r.queries.GetSolicitudes(ctx, int32(offset))
	if err != nil {
		return nil, err
	}
	for _, solicitud := range solicitudes {
		veterinarios, err := r.queries.GetVeterinarios(ctx, solicitud.Email)
		if err != nil {
			return nil, err
		}
		arr_solicitudes = append(arr_solicitudes, solicitudORM(solicitud, veterinarios))
	}
	return arr_solicitudes, nil
}

func solicitudORM(soli sqlc.GetSolicitudesRow, vet []sqlc.GetVeterinariosRow) domain.Solicitud {
	var vetes []domain.Veterinarios
	for _, v := range vet {
		vetes = append(vetes, domain.Veterinarios{
			Matricula: v.Matricula,
			Nombre: v.Nombre,
		})
	}
	return domain.Solicitud{
		Email: soli.Email,
		Nombre: soli.NombreLab,
		Ciudad: soli.CiudadOrigen,
		Fecha: soli.FechaCreacion.Time.Format("02-01-2006"),
		Veterinarios: vetes,
	}
}

func (r *AdminRepository) SolicitudAprobada (ctx context.Context, email string) (string, string, error) {
	err := r.queries.CambiarRol(ctx, sqlc.CambiarRolParams{
		Email: email,
		Column2: sqlc.RolesLaboratorio,
	})
	if err != nil {
		return "", "", err
	}
	usuario, err := r.queries.GetUsuario(ctx, email)
	if err != nil {
		return "", "", err
	}
	return usuario.NombreLab, usuario.ContraseñaHash, nil
}

func (r *AdminRepository) SolicitudRechazada (ctx context.Context, email string) (string, error) {
	return r.queries.EliminarUsuario(ctx, email)
}

func (r *AdminRepository) GetRol (ctx context.Context, email, token string) (string, error) {
	if email != "" {
		rol, err := r.queries.GetRolByEmail(ctx, email)
		return string(rol), err
	}
	rol, err := r.queries.GetRolByToken(ctx, token)
	return string(rol), err
}

func (r *AdminRepository) GetNombreLab (ctx context.Context, email, token string) (string, error) {
	if email != "" {
		nombre, err := r.queries.GetNombreLabByEmail(ctx, email)
		return nombre, err
	}
	nombre, err := r.queries.GetNombreLabByToken(ctx, token)
	return nombre, err
}
