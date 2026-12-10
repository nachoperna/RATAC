package ui

import (
	"RATAC/application"
	"RATAC/domain"
	"RATAC/views"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/a-h/templ"
)

type AdminHandler struct {
	adminService    *application.AdminService
	pacienteService *application.PacienteService
	authService     *application.AuthService
}

func NewAdminHandler(adminService *application.AdminService, pacienteService *application.PacienteService, authService *application.AuthService) *AdminHandler {
	return &AdminHandler{
		adminService:    adminService,
		pacienteService: pacienteService,
		authService:     authService,
	}
}

type DescMicro struct {
	Descripcion string   `json:"descripcion"`
	Diagnostico string   `json:"diagnostico"`
	Imagenes    []string `json:"imagenes"`
	Patologias   []string `json:"patologias"`
	OrganosMacro   []string `json:"OrganosMacro"`
	OrganosMicro   []string `json:"OrganosMicro"`
}

type InformacionDiagnostico struct {
	Categorias map[string]string `json:"fields"`
	DescMicros []DescMicro       `json:"microCards"`
	Imagenes   []string          `json:"images"`
}

type PayloadDiagnostico struct {
	Archivo string                 `json:"archivo"`
	Cambios string                 `json:"cambios"`
	Campos  InformacionDiagnostico `json:"campos"`
}

func (h *AdminHandler) ProcesarDocumento(w http.ResponseWriter, r *http.Request) {
	err := r.ParseMultipartForm(32 << 20)
	if err != nil {
		errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_ARCHIVO, err, "ProcesarDocumento: parsear formulario")
		return
	}
	archivos := r.MultipartForm.File["archivos"]
	var pacientes []domain.Paciente
	var patologias, organos_macro, organos_micro []string

	token, err := r.Cookie(NOMBRE_TOKEN)
	if err != nil {
		// Sin cookie no hay sesion: se responde 401 para que el front redirija al login
		errorAlUsuario(w, http.StatusUnauthorized, MSJ_ERROR_SESION, err, "ProcesarDocumento: sin cookie de sesion")
		return
	}
	email, err := h.authService.GetEmail(r.Context(), token.Value)
	if err != nil {
		// El token ya no es valido: mismo tratamiento que la falta de cookie
		errorAlUsuario(w, http.StatusUnauthorized, MSJ_ERROR_SESION, err, "ProcesarDocumento: token invalido")
		return
	}
	for _, archivo := range archivos {
		contenido, err := archivo.Open() // abrimos el archivo
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_ARCHIVO, err, "ProcesarDocumento: abrir archivo subido")
			return
		}
		defer contenido.Close() // cerramos el archivo luego de usarlo
		var paciente *domain.Paciente
		paciente, patologias, organos_macro, organos_micro, err = h.adminService.ConvertirDocumento(contenido, archivo.Filename, email, r.Context())
		if err != nil {
			nombre, _, _ := strings.Cut(filepath.Base(archivo.Filename), ".")
			_ = h.adminService.BorrarTemporal(nombre, nil)
			titulo, mensaje := mensajeDocumento(err, archivo.Filename)
			log.Printf("[ProcesarDocumento: %s] %v", archivo.Filename, err)
			w.WriteHeader(http.StatusOK)
			views.ErrorTemplate(titulo, mensaje).Render(r.Context(), w)
			return
		}
		pacientes = append(pacientes, *paciente)
	}

	w.WriteHeader(http.StatusOK)
	views.InformacionExtraida(pacientes, patologias, organos_macro, organos_micro).Render(r.Context(), w)
}

func (h *AdminHandler) BorrarTemporal(w http.ResponseWriter, r *http.Request) {
	archivo := r.URL.Query().Get("archivo")
	if archivo == "" {
		w.WriteHeader(200)
		return
	}
	var imagenes []string = r.URL.Query()["imagenes"]

	nombre, _, _ := strings.Cut(filepath.Base(archivo), ".")
	err := h.adminService.BorrarTemporal(nombre, imagenes)
	if err != nil {
		log.Printf("[BorrarTemporal: limpiar formulario] %v", err)
	}
	w.WriteHeader(http.StatusOK)
}

func (h *AdminHandler) AltaDiagnostico(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(32 << 20)

	nombre_original := r.FormValue("archivo")
	nombre_base, _, _ := strings.Cut(filepath.Base(nombre_original), ".")
	cambios, err := strconv.ParseBool(r.FormValue("cambios"))
	if err != nil {
		errorAlUsuario(w, http.StatusBadRequest, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: campo cambios invalido")
		return
	}

	token, err := r.Cookie(NOMBRE_TOKEN)
	if err != nil {
		errorAlUsuario(w, http.StatusUnauthorized, MSJ_ERROR_SESION, err, "AltaDiagnostico: sin cookie de sesion")
		return
	}
	email, err := h.authService.GetEmail(r.Context(), token.Value)
	if err != nil {
		errorAlUsuario(w, http.StatusUnauthorized, MSJ_ERROR_SESION, err, "AltaDiagnostico: token invalido")
		return
	}
	var info_diagnostico InformacionDiagnostico
	err = json.Unmarshal([]byte(r.FormValue("campos")), &info_diagnostico)
	if err != nil {
		errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: JSON de campos invalido")
		return
	}

	if !cambios { // significa que ya se encuentra en el servidor el json temporal y las imagenes temporales
		// renombrar json quitando el "TEMP_" del nombre de archivo
		err = h.adminService.RenombrarTemporal(nombre_base)
		if err != nil {
			errorAlUsuario(w, http.StatusBadRequest, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: renombrar temporal")
			return
		}
		err = h.pacienteService.InsertarDiagnostico(r.Context(), nombre_base)
		if err != nil {
			errorAlUsuario(w, http.StatusBadRequest, mensajeInsercion(err), err, "AltaDiagnostico: insertar en BD")
			return
		}
	} else { // Debemos reprocesar todos los valores de los campos (mas facil que hacer una especie de diff y editar ael json)
		// BORRAMOS json temporal e imagenes no incluidas en el diagnostico final
		huerfanas, err := h.adminService.GetImagenesHuerfanas(info_diagnostico.Imagenes, nombre_original)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: obtener imagenes huerfanas")
			return
		}
		err = h.adminService.BorrarTemporal(nombre_base, huerfanas)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: borrar temporales")
			return
		}

		paciente := mapearCamposAPaciente(info_diagnostico, email)
		err = h.adminService.GenerarJson(nombre_base, paciente)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: generar JSON")
			return
		}
		imagenes := r.MultipartForm.File["imagenes"]
		err = h.adminService.GuardarImagenes(imagenes)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "AltaDiagnostico: guardar imagenes")
			return
		}
		err = h.pacienteService.InsertarDiagnostico(r.Context(), nombre_base)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, mensajeInsercion(err), err, "AltaDiagnostico: insertar en BD")
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	go application.RegistrarAltaDiagnostico(email, info_diagnostico.Categorias["f-protocolo"])
}

func (h *AdminHandler) ShowAdminPanel(w http.ResponseWriter, r *http.Request) {
	token, err := r.Cookie(NOMBRE_TOKEN)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	pacientes, total, err := h.adminService.GetUltimosDiagnosticosCargados(r.Context(), 0, token.Value, false, false, "")
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	es_admin, err := h.adminService.EsAdmin(r.Context(), "", token.Value)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	nombre_lab, err := h.adminService.GetNombreLab(r.Context(), "", token.Value)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// SE DEBE HACER PETICION A LA BD PARA OBTENER ROL REAL CON EL TOKEN
	solicitudes, err := h.adminService.GetSolicitudes(r.Context(), es_admin, 0)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	registros_historial, err := application.GetRegistros(r.Context(), es_admin, 0)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var tabla_historial templ.Component
	if es_admin {
		if len(registros_historial) == 0 {
			tabla_historial = views.SinRegistros(domain.SIN_HISTORIAL)
		} else {
			tabla_historial = views.TablaHistorialYPaginacion(registros_historial, 0)
		}
	}

	var lista_solicitudes templ.Component
	if es_admin {
		lista_solicitudes = views.Solicitudes(solicitudes)
	}
	var tabla_diagnosticos templ.Component 
	if total == 0 {
		tabla_diagnosticos = views.SinRegistros(domain.SIN_DIAGNOSTICO)
	} else {
		tabla_diagnosticos = views.TablaUltimosDiagnosticos(pacientes, 0, total, true)
	}
	var paginacion templ.Component = views.ResultadosRestantes(int8(len(pacientes)), 0, total)
	var header templ.Component = views.HeaderLinks(true, "")

	tmp_aux := template.New("panel_administrador.html").Funcs(template.FuncMap{"render": renderTempl})
	tmp, err := tmp_aux.ParseFiles("./infrastructure/UI/static/panel_administrador.html")
	if err != nil {
		fmt.Printf("Error al parsear el template: %v", err)
		http.Error(w, "No se pudo cargar la página", http.StatusInternalServerError)
		return
	}

	datos := map[string]any{
		"TablaDiagnosticos": tabla_diagnosticos,
		"MostrarPaginacion": total > 0,
		"Paginacion":  paginacion,
		"Header":      header,
		"Solicitudes": lista_solicitudes,
		"EsAdmin": es_admin,
		"Nombre": nombre_lab,
		"TablaHistorial": tabla_historial,
	}
	tmp.Execute(w, datos)
}

func (h *AdminHandler) DiagnosticosByUser(w http.ResponseWriter, r *http.Request) {
	offset, err := getOffset(r.URL.Query().Get("offset"))
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var filtro_nombre, filtro_protocolo bool = false, false
	filtro := r.URL.Query().Get("filtro_busqueda")
	switch filtro {
	case "nombre":
		filtro_nombre = true
	case "protocolo":
		filtro_protocolo = true
	}
	parametro := r.URL.Query().Get("parametro")

	token, err := r.Cookie(NOMBRE_TOKEN)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	pacientes, total, err := h.adminService.GetUltimosDiagnosticosCargados(r.Context(), offset, token.Value, filtro_nombre, filtro_protocolo, parametro)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	views.TablaUltimosDiagnosticos(pacientes, offset, total, false).Render(r.Context(), w)
}

func (h *AdminHandler) GetSolicitudes (w http.ResponseWriter, r *http.Request)  {
	offset, err := getOffset(r.URL.Query().Get("offset"))
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !r.URL.Query().Has("desde_panel") {
		// renderizar templ de error
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	es_admin := true

	// SE DEBE HACER PETICION A LA BD PARA OBTENER ROL REAL CON EL TOKEN
	solicitudes, err := h.adminService.GetSolicitudes(r.Context(), es_admin, uint8(offset))
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	views.Solicitudes(solicitudes).Render(r.Context(), w)
}

func (h *AdminHandler) SolicitudAprobada (w http.ResponseWriter, r *http.Request)  {
	email := r.URL.Query().Get("email")
	nombre, _, err := h.adminService.SolicitudAprobada(r.Context(), email)
	if err != nil {
		views.ErrorTemplate("Error en solicitud", "Hubo un error en el servidor al intentar aprobar la solicitud. Inténtelo nuevamente más tarde o contácte a soporte.").Render(r.Context(), w)
		return
	}
	contraseña := nombre + os.Getenv("CONTRA_AUTOGENERADA")
	err = enviarMailSolicitudAprobada(nombre, email, contraseña)
	if err != nil {
		views.ErrorTemplate("Error en solicitud", "Hubo un error al intentar enviar el mail de aprobación al laboratorio. Inténtelo nuevamente más tarde o contácte a soporte.").Render(r.Context(), w)
		return
	}
	w.WriteHeader(http.StatusOK)
	go application.RegistrarNuevoLaboratorio(email)
}

func (h *AdminHandler) SolicitudRechazada (w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	nombre, err := h.adminService.SolicitudRechazada(r.Context(), email)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(err.Error()))
		return
	}
	err = enviarMailSolicitudRechazada(nombre, email)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(err.Error()))
		return
	}
	w.WriteHeader(http.StatusOK)
	go application.RegistrarSolicitudRechazada(email)
}

func (h *AdminHandler) EditarDiagnostico(w http.ResponseWriter, r *http.Request)  {
	protocolo := r.PathValue("protocolo")
	paciente, _, err := h.pacienteService.GetAllFromPaciente(r.Context(), protocolo, "")
	if err != nil || paciente == nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	patologias, organos_macro, organos_micro, _ := h.adminService.GetDatosCategoria()
	var desc_micro templ.Component = views.InformacionExtraida_DescMicros(*paciente, patologias, organos_macro, organos_micro)

	tmp_aux := template.New("editar_diagnostico.html").Funcs(template.FuncMap{"render": renderTempl})
	tmp, err := tmp_aux.ParseFiles("./infrastructure/UI/static/editar_diagnostico.html")
	if err != nil {
		fmt.Printf("Error al parsear el template: %v", err)
		http.Error(w, "No se pudo cargar la página", http.StatusInternalServerError)
		return
	}

	datos := map[string]any{
		"Protocolo": paciente.Protocolo,
		"Fecha": paciente.Fecha,
		"NombrePaciente": paciente.NombrePaciente,
		"Familia": getValueOrEmpty(paciente.Familia),
		"Especie": getValueOrEmpty(paciente.Especie),
		"Raza": getValueOrEmpty(paciente.Raza),
		"Edad": getValueOrEmpty(paciente.Edad),
		"Solicitante": paciente.Solicitante,
		"Tecnica": paciente.Tecnica,
		"ReferenciasMastocitomas": paciente.ReferenciasMastocitomas,
		"Antecedentes": getValueOrEmpty(paciente.Antecedentes),
		"DescripcionMacroscopica": getValueOrEmpty(paciente.DescripcionMacroscopica),
		"DescMicro":  desc_micro,
	}
	tmp.Execute(w, datos)
}

func (h *AdminHandler) ConfirmarEdicion(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(32 << 20)

	cambios, err := strconv.ParseBool(r.FormValue("cambios"))
	if err != nil {
		errorAlUsuario(w, http.StatusBadRequest, MSJ_ERROR_GENERICO, err, "EdicionDiagnostico: campo cambios invalido")
		return
	}
	var info_diagnostico InformacionDiagnostico
	err = json.Unmarshal([]byte(r.FormValue("campos")), &info_diagnostico)
	if err != nil {
		errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "EdicionDiagnostico: JSON de campos invalido")
		return
	}
	protocolo := info_diagnostico.Categorias["f-protocolo"]
	if cambios {
		nombre_json, err := h.adminService.BorrarJson(protocolo)
		nombre_base, _, _ := strings.Cut(filepath.Base(nombre_json), ".")
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GENERICO, err, "EdicionDiagnostico: error borrar json")
			return
		}
		huerfanas, err := h.adminService.GetImagenesHuerfanas(info_diagnostico.Imagenes, nombre_base)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "EdicionDiagnostico: obtener imagenes huerfanas")
			return
		}
		err = h.adminService.BorrarImagenesHuerfanas(huerfanas)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GENERICO, err, "EdicionDiagnostico: error borrar paciente bd")
			return
		}
		err = h.pacienteService.DeletePaciente(r.Context(), protocolo)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GENERICO, err, "EdicionDiagnostico: error borrar paciente bd")
			return
		}

		token, err := r.Cookie(NOMBRE_TOKEN)
		if err != nil {
			errorAlUsuario(w, http.StatusUnauthorized, MSJ_ERROR_SESION, err, "EdicionDiagnostico: sin cookie de sesion")
			return
		}
		email, err := h.authService.GetEmail(r.Context(), token.Value)
		if err != nil {
			errorAlUsuario(w, http.StatusUnauthorized, MSJ_ERROR_SESION, err, "EdicionDiagnostico: token invalido")
			return
		}
		paciente := mapearCamposAPaciente(info_diagnostico, email)
		err = h.adminService.GenerarJson(nombre_base, paciente)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "EdicionDiagnostico: generar JSON")
			return
		}
		imagenes := r.MultipartForm.File["imagenes"]
		err = h.adminService.GuardarImagenes(imagenes)
		if err != nil {
			errorAlUsuario(w, http.StatusInternalServerError, MSJ_ERROR_GUARDAR, err, "EdicionDiagnostico: guardar imagenes")
			return
		}
		err = h.pacienteService.InsertarDiagnostico(r.Context(), protocolo)
		if err != nil {
			errorAlUsuario(w, http.StatusBadRequest, mensajeInsercion(err), err, "EdicionDiagnostico: insertar en BD")
			return
		}

		go application.RegistrarEdicionDiagnostico(email, protocolo)
	}
	w.WriteHeader(http.StatusOK)
}

func getValueOrEmpty(campo *string) string {
	if campo != nil {
		return *campo
	}
	return ""
}

func mapearCamposAPaciente(info InformacionDiagnostico, email string) domain.Paciente {	
	f := info.Categorias
	ref, _ := strconv.ParseBool(f["f-mastocitomas"])
	return domain.Paciente{
		Protocolo:                   f["f-protocolo"],
		Fecha:                       f["f-fecha"],
		Solicitante:                 f["f-solicitante"],
		Email_Lab:                   email,
		Tecnica:                     f["f-tecnica"],
		Familia:                     new(f["f-familia"]),
		Especie:                     new(f["f-especie"]),
		Raza:                        new(f["f-raza"]),
		Edad:                        new(f["f-edad"]),
		NombrePaciente:              f["f-paciente"],
		ReferenciasMastocitomas:     ref,
		Antecedentes:                new(f["f-antecedentes"]),
		DescripcionMacroscopica:     new(f["f-macroscopica"]),
		Descripciones_microscopicas: mapearDescMicros(info.DescMicros),
	}
}

func mapearDescMicros(cards []DescMicro) []domain.Descripcion_microscopicas {
	var descripciones []domain.Descripcion_microscopicas
	for _, c := range cards {
		d := c.Diagnostico
		descripciones = append(descripciones, domain.Descripcion_microscopicas{
			Descripcion: c.Descripcion,
			OrganosMacro: c.OrganosMacro,
			OrganosMicro: c.OrganosMicro,
			Diagnostico: domain.Diagnostico{
				Descripcion: &d,
				Imagenes:    rutaCorrectaImagenes(c.Imagenes),
				Patologias: c.Patologias,
			},
			TablaGrado: []domain.Grado_oncologico{},
		})
	}
	return descripciones
}

func rutaCorrectaImagenes(imagenes []string) []string {
	var aux []string
	for _, img := range imagenes {
		if strings.HasPrefix(img, "/IMAGENES/") {
			aux = append(aux, strings.TrimPrefix(img, "/"))
		} else {
			aux = append(aux, fmt.Sprintf("IMAGENES/%s", img))
		}
	}
	return aux
}

func (h *AdminHandler) DescargaDiagnostico (w http.ResponseWriter, r *http.Request) {
	protocolo := r.PathValue("protocolo")
	archivos, err := filepath.Glob(fmt.Sprintf("Histopatología/*%s*", protocolo))
	if err != nil || archivos == nil {
		views.ErrorTemplate("Error", "Parece que hubo un error en la descarga del diagnostico. Inténtelo nuevamente más tarde o contacte a soporte.").Render(r.Context(), w)
		return
	}
	archivo := archivos[0] // deberia haber uno solo de todas formas
	if filepath.Ext(archivo) == ".pdf" {
		w.Header().Set("Content-type", "application/pdf")
	} else {
		w.Header().Set("Content-type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment;filename=%s", filepath.Base(archivo)))
	contenido, err := os.Open(archivo)
	if err != nil {
		views.ErrorTemplate("Error", "Parece que hubo un error en la descarga del diagnostico. Inténtelo nuevamente más tarde o contacte a soporte.").Render(r.Context(), w)
		return
	}
	defer contenido.Close()
	contenido.WriteTo(w)
}

func (h *AdminHandler) RenderSoporteForm (w http.ResponseWriter, r *http.Request) {
	views.SoporteForm().Render(r.Context(), w)
}

func (h *AdminHandler) EnviarSoporteForm (w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		views.ErrorTemplate("Error al enviar", "No se pudo enviar mail a soporte en este momento. Inténtelo de nuevo en otro momneto.").Render(r.Context(), w)
		return
	}
	descripcion_problema := r.FormValue("descripcion")
	err = enviarMailSoporte(descripcion_problema)
	if err != nil {
		views.ErrorTemplate("Error al enviar", "No se pudo enviar mail a soporte en este momento. Inténtelo de nuevo en otro momneto.").Render(r.Context(), w)
		return
	}
	views.SoporteFormEnviado().Render(r.Context(), w)
}

func (h *AdminHandler) RecargaHistorial (w http.ResponseWriter, r *http.Request) {
	token, err := r.Cookie(NOMBRE_TOKEN)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	es_admin, err := h.adminService.EsAdmin(r.Context(), "", token.Value)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var offset uint16 = 0
	if r.URL.Query().Has("next") {
		aux, _ := strconv.Atoi(r.URL.Query().Get("next"))
		offset = uint16(aux) + domain.LIMIT_HISTORIAL
	} else if r.URL.Query().Has("prev"){
		aux, _ := strconv.Atoi(r.URL.Query().Get("prev"))
		offset = uint16(aux) - domain.LIMIT_HISTORIAL
	} 	
	registros_historial, err := application.GetRegistros(r.Context(), es_admin, offset)
	if err != nil {
		// renderizar templ de error
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	views.TablaHistorialYPaginacion(registros_historial, offset).Render(r.Context(), w)
}
