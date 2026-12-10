package application

import (
	"RATAC/domain"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

var tipos_validos = map[string]bool{
	"application/pdf": true,
	"application/zip": true,
}

var (
	ErrTipoArchivoInvalido = errors.New("el archivo no es un PDF ni un DOCX")
	ErrDocumentoIlegible   = errors.New("no se pudo leer el contenido del archivo")
	ErrFormatoDesconocido  = errors.New("el documento no tiene el formato de diagnostico esperado")
	ErrDiagnosticoRepetido = errors.New("el diagnostico ya esta registrado en el sistema")
)

const (
	ROL_ADMIN       string = "admin"
	ROL_LABORATORIO string = "laboratorio"
	ROL_SOLICITANTE string = "solicitante"
)

type AdminService struct {
	adminRepo domain.AdminRepository
}

func NewAdminService(adminRepo domain.AdminRepository) *AdminService {
	return &AdminService{
		adminRepo: adminRepo,
	}
}

func (s *AdminService) ConvertirDocumento(archivo multipart.File, nombre, email string, ctx context.Context) (*domain.Paciente, []string, []string, []string, error) {
	buffer := make([]byte, 512) // necesitamos generar un pequeño buffer en memoria RAM de 512 BYTES para leer los primeros bytes del archivo
	_, err := archivo.Read(buffer)
	if err != nil {
		return nil, nil, nil, nil, ErrDocumentoIlegible
	}
	archivo.Seek(0, 0)
	tipo := http.DetectContentType(buffer) // detectamos el tipo del archivo segun su contenido
	if !tipos_validos[tipo] {
		return nil, nil, nil, nil, ErrTipoArchivoInvalido
	}

	os.MkdirAll("./ArchivosTemporales", os.ModePerm)
	tmpFile, err := os.CreateTemp("./ArchivosTemporales/", fmt.Sprintf("TEMP_%s", nombre))
	if err != nil {
		return nil, nil, nil, nil, errors.New("Error al crear archivo temporal")
	}
	defer os.Remove(tmpFile.Name())

	_, err = io.Copy(tmpFile, archivo)
	if err != nil {
		return nil, nil, nil, nil, errors.New("Error al copiar contenido a archivo temporal")
	}
	tmpFile.Close()

	// Aca se debe llamar a ejecucion de diag_to_json.py / pdf_to_json.py
	// cmd := exec.Command("docker", "compose", "exec", "app", "python3", "ProcesadoJsons/diag_to_json.py", tmpFile.Name())
	cmd := exec.Command("python3", "ProcesadoJsons/diag_to_json.py", tmpFile.Name(), nombre, email)
	var stderr, stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err != nil { // significa que python termino su ejecucion con un codigo de salida distinto a 0
		return nil, nil, nil, nil, fmt.Errorf("%w: %s", ErrFormatoDesconocido, strings.TrimSpace(stderr.String()))
	}

	// Pasamos el json obtenido a la capa de infraestructura para que lo mapee a nuestro objeto y lo retorne
	paciente, patologias, organos_macro, organos_micro, err := s.adminRepo.MapeoDocumento(stdout)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("%w: %v", ErrFormatoDesconocido, err)
	}
	// Obtenemos el protocolo del paciente y buscamos si ya estaba registrado en nuestro sistema
	if s.adminRepo.PacienteYaRegistrado(ctx, paciente.Protocolo) {
		return nil, nil, nil, nil, ErrDiagnosticoRepetido
	}
	return paciente, patologias, organos_macro, organos_micro, nil
}

func (s *AdminService) BorrarTemporal(archivo string, imagenes []string) error {
	err := os.Remove(fmt.Sprintf("JSONS/TEMP_%s.json", archivo))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	err = s.BorrarImagenesHuerfanas(imagenes)
	if err != nil {
		return err
	}
	return nil
}

func (s *AdminService) BorrarImagenesHuerfanas(imagenes []string) error {
	for _, img := range imagenes {
		err := os.Remove(strings.TrimPrefix(img, "/"))
		if err != nil && !os.IsNotExist(err){
			return err
		}
	}
	return nil
}

func (s *AdminService) RenombrarTemporal(nombre string) error {
	json, err := filepath.Glob(fmt.Sprintf("JSONS/*%s*.json", nombre))
	if err != nil {
		return err
	}
	if json == nil {
		return errors.New("No se encontro el archivo json")
	}

	err = os.Rename(json[0], fmt.Sprintf("JSONS/%s.json", nombre))
	if err != nil {
		return err
	}

	return nil
}

func (s *AdminService) GetImagenesHuerfanas(imagenes []string, nombre string) ([]string, error) {
	imgs, err := filepath.Glob(fmt.Sprintf("IMAGENES/*%s*", nombre))
	if err != nil {
		return nil, err
	}

	var huerfanas []string
	for _, img := range imgs {
		// La imagen es huerfana si no pertenece a la informacion de diagnostico final
		if !slices.Contains(imagenes, "/"+img) {
			huerfanas = append(huerfanas, img)
		}
	}
	return huerfanas, nil
}

func (s *AdminService) GenerarJson(nombre string, paciente domain.Paciente) error {
	archivo, err := os.Create(fmt.Sprintf("JSONS/%s.json", nombre))
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(archivo)
	encoder.SetIndent("", "    ")
	encoder.SetEscapeHTML(true)
	err = encoder.Encode(paciente)
	if err != nil {
		return err
	}
	return nil
}

func (s *AdminService) GuardarImagenes(imagenes []*multipart.FileHeader) error {
	for _, img := range imagenes {
		nueva_imagen, err := os.Create(fmt.Sprintf("IMAGENES/%s", img.Filename))
		if err != nil {
			return err
		}
		contenido, err := img.Open()
		if err != nil {
			return err
		}
		defer contenido.Close()
		_, err = io.Copy(nueva_imagen, contenido)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *AdminService) BorrarJson(nombre string) (string, error) {
	jsons, _ := filepath.Glob(fmt.Sprintf("JSONS/*%s*.json", nombre))
	return jsons[0], os.Remove(jsons[0])
}

func (s *AdminService) GetUltimosDiagnosticosCargados(ctx context.Context, offset int16, token string, byNombre, byProtocolo bool, parametro string) ([]domain.Paciente, int32, error) {
	diagnosticos, total, err := s.adminRepo.GetUltimosDiagnosticosCargados(ctx, offset, token, byNombre, byProtocolo, parametro)
	if err != nil {
		return nil, 0, err
	}
	return diagnosticos, total, nil
}

func (s *AdminService) GetSolicitudes(ctx context.Context, es_admin bool, offset uint8) ([]domain.Solicitud, error) {
	if !es_admin {
		return nil, nil
	}
	solicitudes, err := s.adminRepo.GetSolicitudes(ctx, offset)
	if err != nil {
		return nil, err
	}
	return solicitudes, nil
}

func (s *AdminService) SolicitudAprobada (ctx context.Context, email string) (string, string, error) {
	return s.adminRepo.SolicitudAprobada(ctx, email)
}

func (s *AdminService) SolicitudRechazada (ctx context.Context, email string) (string, error) {
	return s.adminRepo.SolicitudRechazada(ctx, email)
}

func (s *AdminService) GetRol (ctx context.Context, email string, token string) (string, error) {
	return s.adminRepo.GetRol(ctx, email, token)
}

func (s *AdminService) EsAdmin (ctx context.Context, email, token string) (bool, error) {
	rol, err := s.GetRol(ctx, email, token)
	return rol == ROL_ADMIN, err
}

func (s *AdminService) GetNombreLab (ctx context.Context, email string, token string) (string, error) {
	return s.adminRepo.GetNombreLab(ctx, email, token)
}

func (s *AdminService) GetDatosCategoria () ([]string, []string, []string, error) {
	patologias, _ := s.LeerArchivo(domain.RUTA_PATOLOGIAS)
	organos_macro, _ := s.LeerArchivo(domain.RUTA_ORGANOS_MACRO)
	organos_micro, _ := s.LeerArchivo(domain.RUTA_ORGANOS_MICRO)
	return patologias, organos_macro, organos_micro, nil
}

func (s *AdminService) LeerArchivo (ruta string) ([]string, error) {
	archivo, err := os.Open(ruta)
	if err != nil {
		return nil, fmt.Errorf("abrir %s: %w", ruta, err)
	}
	defer archivo.Close()

	var entradas []string
	vistos := make(map[string]struct{})

	scanner := bufio.NewScanner(archivo)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	primeraLinea := true
	for scanner.Scan() {
		linea := scanner.Text()

		if primeraLinea {
			linea = strings.TrimPrefix(linea, "\ufeff") // BOM UTF-8
			primeraLinea = false
		}

		linea = strings.TrimSpace(linea)
		if linea == "" {
			continue
		}

		clave := strings.ToLower(linea)
		if _, existe := vistos[clave]; existe {
			continue
		}
		vistos[clave] = struct{}{}
		entradas = append(entradas, linea)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("leer %s: %w", ruta, err)
	}

	return entradas, nil
}

func (s *AdminService) EscribirArchivo (ruta string) ([]string, error) {
	archivo, err := os.Open(ruta)
	if err != nil {
		return nil, fmt.Errorf("abrir %s: %w", ruta, err)
	}
	defer archivo.Close()

	var entradas []string
	vistos := make(map[string]struct{})

	scanner := bufio.NewScanner(archivo)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	primeraLinea := true
	for scanner.Scan() {
		linea := scanner.Text()

		if primeraLinea {
			linea = strings.TrimPrefix(linea, "\ufeff") // BOM UTF-8
			primeraLinea = false
		}

		linea = strings.TrimSpace(linea)
		if linea == "" {
			continue
		}

		clave := strings.ToLower(linea)
		if _, existe := vistos[clave]; existe {
			continue
		}
		vistos[clave] = struct{}{}
		entradas = append(entradas, linea)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("leer %s: %w", ruta, err)
	}

	return entradas, nil
}
