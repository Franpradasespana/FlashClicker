// Package platform hace lo que depende del sistema operativo: el ratón
// virtual, leer las teclas globales, los permisos y la captura de pantalla.
//
// Funciones que ofrece cada sistema:
//
//	NewMouse() (engine.Mouse, error)
//	ListenKeys(func(code, value int, source string))  // códigos de tecla de Linux
//	PermissionsOK() bool
//	NeedsPermissionGrant() bool
//	GrantPermissions() error
//	Screenshot() (image.Image, error)                 // todo el escritorio
//	TrayAvailable() bool
package platform

// KeyHandler recibe cada tecla: code con los códigos de Linux, value 1 = pulsada,
// 0 = soltada, 2 = repetición; source identifica el teclado.
type KeyHandler func(code, value int, source string)

// Nombres de los dispositivos virtuales (se excluyen al buscar teclados).
const (
	VirtualMouseName   = "FlashClicker raton virtual"
	VirtualPointerName = "FlashClicker puntero virtual"
)
