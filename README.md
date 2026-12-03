# Agente de impresión

Programa para Windows 10/11 que imprime los tickets, comandas y stickers del ERP sin servidor local en las PCs de los usuarios. Se instala **una vez por local**, en la PC que tiene la impresora USB, o en cualquier PC siempre encendida si la impresora es de red.

El agente se conecta al ERP del cliente por http o https y le pregunta cada 2 segundos si hay trabajos. Los imprime en crudo, por la cola de Windows o por red en el puerto 9100, y reporta el resultado. No abre puertos ni guarda la sesión de ningún usuario. El backend arma los bytes finales (ESC/POS, ZPL o EPL), así que el agente casi nunca cambia.

## Instalación

1. En el ERP, entre a **Preferencias → Impresoras → Agentes de impresión** y cree un agente para el local.
2. Descargue el **instalador para Windows**. El archivo trae la dirección del servidor y un código de vinculación válido por 15 minutos.
3. En la PC de la impresora, haga doble clic en el instalador y acepte el permiso de administrador.
   - El instalador todavía no tiene firma de código, así que Windows puede mostrar **"Windows protegió su PC"**. Haga clic en **Más información → Ejecutar de todas formas**.
4. El instalador hace lo siguiente:
   - vincula el agente;
   - copia el programa a `C:\Program Files\PrintAgent\`;
   - instala el servicio **Agente de impresión** (`PrintAgent`) con inicio automático;
   - lo arranca y muestra las impresoras que encontró.
5. Vuelva al ERP y asigne el agente a cada impresora térmica. Indique la conexión:
   - **impresora instalada**: el nombre exacto que tiene en Windows;
   - **red**: `IP` o `IP:puerto`.

Para volver a vincular el agente, por ejemplo si el código venció o se revocó el agente, descargue un instalador nuevo desde el ERP y ejecútelo otra vez. El instalador reemplaza la configuración y el programa.

### Limitación del servicio

El servicio corre como **LocalSystem**. No ve las impresoras agregadas solo para un usuario ni las compartidas desde otra PC (`\\otraPC\impresora`). Para esos casos:

- instale el agente en la PC que tiene la impresora USB; o
- instale la impresora como local para todos los usuarios.

**"Impreso"** quiere decir que la cola de Windows, o la impresora de red, aceptó el trabajo, igual que con el servidor local anterior. El agente no consulta si la impresora tiene papel.

## Subcomandos

| Comando | Qué hace |
|---|---|
| *(doble clic, sin comando)* | Instala con los datos del instalador; si no los trae, los pregunta |
| `install -server URL -code CÓDIGO` | Instala y vincula con esa dirección y ese código |
| `uninstall` | Quita el servicio, la configuración y el programa |
| `status` | Muestra la versión, el estado del servicio, el servidor, las impresoras de la PC y si hay conexión |
| `test [impresora \| IP:puerto]` | Imprime un ticket de prueba; sin argumento muestra la lista para elegir |
| `run [-config RUTA]` | Corre el agente. Es lo que usa el servicio; en una consola corre hasta Ctrl+C |
| `version` | Muestra la versión |

`setup`, `install`, `uninstall` y `status` piden permisos de administrador. `status` los pide porque la configuración guarda el token del agente y solo SYSTEM y los administradores pueden leerla.

## Archivos

- Programa: `C:\Program Files\PrintAgent\print-agent.exe`
- Configuración: `C:\ProgramData\PrintAgent\config.json`, con la dirección del servidor, el token y el número de agente. La carpeta queda solo para SYSTEM y Administradores.
- Logs: `C:\ProgramData\PrintAgent\logs\print-agent.log`. Rota a los 5 MB, guarda 5 archivos y los borra a los 30 días.

## Diagnóstico

1. `print-agent status`. Si dice **Conexión** con un error, el mensaje indica qué pasa:
   - servidor inalcanzable;
   - token rechazado (401): hay que volver a vincular;
   - el servidor redirige a otra dirección: reinstale con esa dirección, por ejemplo con `https://`.
2. `print-agent test` para comprobar que la impresora recibe datos desde esta PC.
3. El log registra cada trabajo impreso o fallido. Los errores de conexión se anotan una sola vez, hasta que cambian.
4. En el ERP, la pestaña **Trabajos** muestra cada trabajo con su estado y error, y permite reintentarlo.

Si se corta la red justo después de imprimir, el agente guarda el resultado y lo reenvía. Si el servidor le vuelve a entregar el mismo trabajo, no lo imprime dos veces. La excepción es un reinicio del servicio justo en ese momento: entonces el ticket puede salir dos veces.

## Actualizaciones

El agente se actualiza solo. Cuando el ERP del cliente tiene una versión nueva, el agente:

1. la descarga de su propio servidor;
2. comprueba el sha256 y la **firma ed25519**;
3. reemplaza el programa y sale con código 3;
4. Windows reinicia el servicio con la versión nueva.

Una versión sin firma válida no se instala, y el agente sigue imprimiendo con la versión que tiene. Las compilaciones `dev` (locales) nunca se actualizan.

## Publicar una versión

1. **Una sola vez:** generar la clave de firma fuera del repo y guardarla como secreto.
   - Comando: `go run ./tools/release keygen -out "%USERPROFILE%\.print-agent\signing.key"`.
   - Imprime solo la clave pública, que va en `internal/update/pubkey.go`.
   - Guarde el contenido del archivo `signing.key` en el secreto **`PRINT_AGENT_SIGNING_KEY`** del repositorio en GitHub (Settings → Secrets and variables → Actions).
   - No lo commitee ni lo comparta. Si se pierde, hay que generar otra clave y publicar a mano una versión con la clave pública nueva.
2. Cree y suba un tag `vX.Y.Z`, por ejemplo `git tag v1.0.0 && git push origin v1.0.0`. El workflow `release`:
   - corre `go vet` y las pruebas;
   - compila `print-agent-windows-amd64.exe` y `print-agent-windows-386.exe`;
   - los firma, y falla si el secreto no corresponde a la clave de `pubkey.go`;
   - publica el release con `latest.json`.
3. En cada ERP, el ajuste avanzado **`PRINT_AGENT_RELEASES_URL`** debe ser `https://github.com/<dueño>/print-agent/releases/latest/download/`. El backend descarga cada versión una vez, comprueba su sha256 y la sirve a sus agentes.

## Compilar localmente

Requiere Go (la versión de `go.mod`).

```bash
go vet ./... && go test ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.version=1.0.0" -o dist/print-agent-windows-amd64.exe ./cmd/print-agent
GOOS=windows GOARCH=386   go build -trimpath -ldflags "-s -w -X main.version=1.0.0" -o dist/print-agent-windows-386.exe   ./cmd/print-agent
```

Sin `-X main.version` el binario queda como `dev` y no se actualiza solo.

Para probarlo sin instalar el servicio, cree un `config.json` con `server_url` y un `token` obtenido con `POST /api/print-agent/pair`. Después ejecute `print-agent run -config config.json`; los logs quedan en una carpeta `logs` junto al archivo.
