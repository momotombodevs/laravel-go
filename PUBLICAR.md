# Cómo publicar los paquetes

En Go no hay un registro al que se suben los paquetes: una versión de un módulo es un tag de git. Cada paquete de este repo es un módulo propio en su carpeta (por ejemplo `zipstream/`), así que su tag lleva la carpeta delante: `zipstream/v0.1.0`. Cuando el tag existe en GitHub, `go get github.com/momotombodevs/laravel-go/zipstream@v0.1.0` funciona, y [pkg.go.dev](https://pkg.go.dev) muestra la documentación después de que el proxy de Go descarga esa versión.

El workflow [`release.yml`](.github/workflows/release.yml) hace todo eso solo. Corre cuando el workflow `CI` termina bien en `main`, y por cada módulo cuya versión más nueva del `CHANGELOG.md` todavía no tiene tag:

1. crea el tag `<carpeta>/v<versión>` en el commit que pasó CI;
2. crea un GitHub Release con la sección de esa versión del `CHANGELOG.md`;
3. le pide la versión al proxy de Go (`proxy.golang.org`), para que pkg.go.dev la liste.

Publicar es, entonces, poner la versión en el `CHANGELOG.md` y hacer merge. No hace falta ningún secreto: el workflow usa el `GITHUB_TOKEN` del repo.

Una versión publicada no se puede reemplazar: el proxy de Go guarda para siempre el código de cada tag, aunque borres el tag. Si sale mal, publica otra versión, y si es grave, retírala (ver abajo). Por eso, antes de hacer merge de un cambio de versión, revisa todo con los pasos de abajo.

## Configuración inicial (una sola vez)

1. **El repo se llama como los módulos.** Los `go.mod` dicen `github.com/momotombodevs/laravel-go/<carpeta>`, así que el repo tiene que ser `github.com/momotombodevs/laravel-go` y público. Si cambia el nombre, cambia también la primera línea de cada `go.mod`.
2. **Permisos del workflow.** En Settings → Actions → General → Workflow permissions, deja que los workflows puedan escribir (`Read and write permissions`), porque el release crea tags y releases.
3. **Proteger `main` (recomendado).** En Settings → Branches, exige que el workflow `CI` pase antes de hacer merge. El release de todas formas solo corre después de un `CI` exitoso en `main`.

## Publicar una versión nueva de un paquete

1. **Anota los cambios** mientras trabajas, en una sección `## Unreleased` arriba de `<carpeta>/CHANGELOG.md`. Esa sección se vuelve las notas del GitHub Release.
2. **Pon la versión** con el script, desde la raíz del repo. La primera vez se da la versión exacta:

   ```shell
   scripts/bump-version.sh zipstream 0.1.0
   ```

   Después basta con `patch`, `minor` o `major`. Mientras un paquete esté en `0.y.z`, un cambio que rompe la API pública usa `minor` (`0.1.3` → `0.2.0`). Rompe la API quitar o renombrar algo exportado, cambiar una ruta, un nombre de comando o una variable de entorno, agregar un ajuste obligatorio o cambiar una migración. Cualquier otro cambio usa `patch` (`0.1.3` → `0.1.4`).

   El script convierte `## Unreleased` en `## 0.1.4 - <fecha de hoy>`. Si no hay sección `## Unreleased` o está vacía, no cambia nada. Se niega a pasar a `2.0.0` o más: en Go, la versión 2 de un módulo necesita otra ruta (`.../zipstream/v2`), y eso es un cambio aparte.
3. **Revisa todo localmente**, desde la raíz del repo:

   ```shell
   make check
   ```

   Corre en cada módulo `gofmt`, `go mod tidy`, golangci-lint, las pruebas con `-race` y `govulncheck`. Las herramientas están en `tools/go.mod`, así que no hay que instalar nada aparte de Go: la primera vez Go descarga lo que falte. Para un solo módulo: `make check MODULE=zipstream`.

   Los archivos que un paquete incrusta con `//go:embed` (vistas, assets) se publican porque están en git. Si un paquete compila assets con Vite, commitea la carpeta compilada antes de subir la versión.
4. **Abre un PR** con el cambio. Cuando `CI` pase, haz merge a `main`.
5. **Confirma la publicación.** En la pestaña Actions, el workflow `Release` dice qué tags creó. El tag y el release quedan en la página Releases del repo (`gh release list`), y la documentación aparece en `https://pkg.go.dev/github.com/momotombodevs/laravel-go/<carpeta>` unos minutos después.

   Si una corrida crea algunos tags y falla en otros, vuelve a correr `Release` desde Actions (`Run workflow`): salta los tags que ya existen. No crees estos tags a mano.

## Publicar un paquete nuevo

Es igual que una versión nueva, con dos cosas más:

1. **Estructura:** el paquete va en su carpeta, con su `go.mod` (`module github.com/momotombodevs/laravel-go/<carpeta>`, la misma línea `go` y la misma versión de `go.laravel.com` que los demás), su `README.md`, `CHANGELOG.md` y `LICENSE.md`, y una fila en la tabla del `README.md` de la raíz. Las reglas están en [AGENTS.md](AGENTS.md).
2. **Primera versión exacta:** `scripts/bump-version.sh <carpeta> 0.1.0`.

## Publicar a mano (sin el workflow)

Solo si el workflow no está disponible. Desde la raíz del repo, con los cambios ya en `main`:

```shell
git tag zipstream/v0.1.0
git push origin zipstream/v0.1.0
gh release create zipstream/v0.1.0 --title "zipstream v0.1.0" --notes "..."
curl https://proxy.golang.org/github.com/momotombodevs/laravel-go/zipstream/@v/v0.1.0.info
```

## Retirar una versión

Una versión publicada no se puede borrar del proxy de Go. Si salió con un error grave, publica una versión nueva que agregue una directiva `retract` al `go.mod` del módulo:

```text
retract v0.1.0 // Rompe las subidas en paralelo.
```

`go get` deja de elegir las versiones retiradas, y `go list -m -u` avisa a las apps que ya las usan. Las apps que ya la tienen siguen compilando.
