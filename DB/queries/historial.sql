-- name: RegistrarMovimiento :exec
INSERT INTO Historial (
      recurso, protocolo, operacion, fecha_modificacion, email_lab
) VALUES ( $1, $2, $3, NOW(), $4 );

-- name: GetHistorial :many
SELECT * FROM Historial
ORDER BY fecha_modificacion DESC
LIMIT $1 OFFSET $2;
