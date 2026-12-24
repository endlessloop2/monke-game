# 🐒 Monke

RPG cooperativo de monos en un mundo de bloques 2D, para jugar con amigos desde el navegador, la tablet o Linux.
Trepa, balancéate en lianas, come bananas con superpoderes y dispara cocos.

*Co-op 2D block-world monkey RPG written in Go. Runs in the browser (WebAssembly) and natively on Linux. The game is in Spanish.*

[![Lianas, cáscaras, un ladrón de bananas y explosiones en cadena](docs/demo.webp)](docs/demo.mp4)

**[▶ Ver la demo con sonido](docs/demo.mp4)** (39 segundos)

| Combate | Habilidades | Tablet |
|---|---|---|
| ![Combate en la selva](docs/combate.png) | ![Panel de habilidades](docs/habilidades.png) | ![Mandos táctiles](docs/tablet.png) |

## Qué tiene

- **Mundo de bloques** generado, con cuevas, árboles y lianas: todo se rompe y se coloca.
- **Multijugador** hasta 8, con partida guardada y reconexión automática.
- **Dos especies:** gibón (ágil, pega más cuanto más rápido va) y gorila (lento y durísimo).
- **Doce habilidades**, niveles, mejoras y bestiario.
- **Seis armas** con rarezas, entre ellas coco-pistola, escopeta de cacahuetes y bazuca de piña.
- **Enemigos con nivel y manías:** explosivos, ladrones, cobardes... y versiones de élite. Resbalan con las cáscaras
  de banana, igual que tus amigos.
- **Animales pacíficos** que se hacen amigos con una banana, y mascotas que se quedan contigo.
- **Dificultad** fija o que se adapta sola a cómo les va.
- **Teclado y ratón, mando o táctil.** Se cambia de uno a otro sobre la marcha, sin configurar nada.

## Jugar

Necesitas [Go](https://go.dev/dl/) (la versión de `go.mod` o posterior) y `make`.

```sh
make play   # en este equipo: http://127.0.0.1:8080
make host   # también para tablet y amigos de tu red; la terminal muestra las direcciones
```

Versión nativa en Kubuntu, Ubuntu o Debian:

```sh
make deps   # una sola vez: bibliotecas gráficas (pide sudo)
make run    # en solitario
go run ./cmd/monke -servidor 192.168.1.20:8080 -nombre Ana -especie gorila   # partida de un amigo
```

> **Aviso:** no hay contraseñas. Cualquiera que llegue al servidor puede entrar, y quien use tu nombre lleva tu
> mono. Está pensado para una red de confianza, no para abrirlo a internet.

La partida se guarda cada 10 segundos y al cerrar con Ctrl+C, en `partida.db` (`solo.db` la nativa).

## Controles

| Tecla | Acción |
|---|---|
| A/D o flechas | moverse; en una liana, balancearse |
| Espacio | saltar (desde una liana, con impulso) |
| W/S | trepar por troncos, lianas y hojas; S baja de una copa |
| Clic izquierdo / derecho | golpear y romper / colocar |
| F, R | atacar hacia el ratón, cambiar de arma |
| Z, X, C | habilidades activas |
| E | comer banana, revivir con ella a un amigo caído o dársela a un animal |
| Tab | panel: mejoras, armas, habilidades y bestiario |
| 1-0 o rueda | elegir |
| Q | sonidos de mono: ¡UH UH AH AH! |
| M, N | silenciar música, silenciar sonidos |
| H, F11, Intro | ayuda, pantalla completa, consola |

En tablet, los mandos aparecen al tocar la pantalla, y el panel se abre tocando la barra de vida.

**Bananas:** roja = turbo, azul = salto lunar, verde = escudo, dorada = todo. Curan y dejan cáscara.

### Con mando

Para mandos de tipo Xbox, por USB o Bluetooth. Conéctalo y pulsa un botón: la ayuda en pantalla cambia sola.
Los botones de pelea son como en Brawlhalla, y los gatillos quedan para los bloques.

| Mando | Acción |
|---|---|
| Palanca izquierda | moverse, trepar y balancearse |
| A | saltar |
| X | atacar |
| Y, B, LB | habilidades activas |
| RT | romper lo primero que haya hacia donde apuntas |
| LT | colocar un bloque en el primer hueco hacia donde apuntas |
| Palanca derecha | apuntar; suelta, atacas al enemigo más cercano o hacia donde caminas |
| RB | atacar también, para no soltar la palanca derecha |
| Cruceta izquierda / derecha | elegir en la barra |
| Cruceta arriba / abajo | cambiar de arma / comer banana, revivir o dársela a un animal |
| L3 o R3 (pulsar una palanca hacia dentro) | sonidos de mono: ¡UH UH AH AH! |
| Start (☰) | panel: palanca o cruceta para moverse, A elige, LB y RB cambian de pestaña, B cierra |
| Back (⧉) | mostrar u ocultar la ayuda |

Si no responde:

- **En el navegador**, los mandos solo funcionan en páginas seguras. Vale `http://127.0.0.1:8080`, pero al entrar por
  la IP de otro equipo (`make host`) puede que no. En ese caso usa la versión nativa con `-servidor`.
- **«No reconozco este mando»** significa que no se sabe qué botón es cada cual. Algunos tienen un interruptor de
  modo: ponlo en XInput o Xbox.
- **En Linux**, `ls /dev/input/js*` debe mostrar un `js0` al conectarlo.

La versión nativa también compila en Windows, sin `make`: `go run ./cmd/monke -servidor 192.168.1.20:8080 -nombre Ana`.

## Enemigos

Cada especie pelea a su manera. Avisan antes de atacar: si lees el aviso, los esquivas.

| Enemigo | Cómo pelea |
|---|---|
| Jabalí | escarba y embiste en línea recta. Atropella a los demás enemigos y, si choca con una pared, se queda aturdido |
| Serpiente | espera quieta y salta si te acercas |
| Murciélago | duerme en el techo de las cuevas, baja en picado y se aleja |

**Gritar sirve para algo:** despierta murciélagos, espanta a los cobardes y atrae a los jabalíes, por ejemplo hacia un muro.

### Manías

Uno de cada cuatro enemigos tiene una manía, y los de élite siempre. Lo dice el letrero que llevan encima.

| Manía | Qué hace |
|---|---|
| Explosivo | al morir parpadea un momento y revienta: abre un cráter y daña a los demás enemigos, no a ti |
| Cobarde | huye cuando le queda poca vida |
| Furioso | herido, corre más y golpea también a los suyos |
| Ladrón | te quita una banana y escapa; si lo tumbas, vuelve a ti |
| Doble | al morir se parte en dos pequeños |
| Jefe | al verte, llama a los que estén cerca |

## Animales

No se pueden matar: si les pegas, huyen. Con una banana (E, a su lado) te acompañan tres minutos y ayudan a su manera.
Si estás herido, la banana es para ti y no para quien ya te acompaña.
Con tres bananas al mismo animal **lo adoptas**: se queda contigo y se guarda con tu progreso.

| Animal | Cómo ayuda |
|---|---|
| Capibara | calma un rato a los enemigos cercanos, menos a los de élite |
| Tucán | suelta fruta de vez en cuando |
| Armadillo | se hace bola y tumba enemigos como bolos; si le pegas, también rueda |
| Loro | repite tu grito, así que asusta el doble |
| Rana | caza murciélagos con la lengua (a los de élite solo los hiere); vive en las cuevas |
| Perezoso | va a tu espalda y aturde a quien se acerque; suelto, duerme en una liana y, si la cortas, cae encima de quien esté debajo |

- Hay una mascota por mono. Para cambiarla, adopta otra. Si la tumban, descansa un poco y vuelve; una banana la anima.
- Una **banana dorada** a un enemigo aturdido lo pone de tu lado un rato.

## Consola

Se escribe en la terminal del servidor o, dentro del juego, con Intro (solo desde el mismo equipo que el servidor).

| Orden | Qué hace |
|---|---|
| `spawn [nombre]` | lleva a todos, o a uno, al inicio |
| `traer <nombre>` | lleva a todos con ese jugador |
| `curar [nombre]` | vida completa, y levanta a los caídos |
| `dar <nombre> <cosa> [cantidad]` | por ejemplo, `dar Ana coco 10` |
| `nivel <nombre> <número>` | cambia el nivel y devuelve sus puntos |
| `reiniciar <nombre>` | progreso a cero |
| `limpiar` | quita los enemigos |
| `enemigo <tipo> <nombre> [nivel] [elite] [manía]` | hace aparecer uno junto a un jugador, por ejemplo `enemigo jabali Ana 3 explosivo` |
| `animal <tipo> <nombre>` | hace aparecer un animal junto a un jugador, por ejemplo `animal capibara Ana` |
| `dificultad [facil\|normal\|dificil\|auto]` | cómo salen los enemigos; se guarda con la partida |
| `mundo nuevo [semilla]` | mundo desde cero; antes guarda una copia del anterior |
| `decir`, `jugadores`, `expulsar`, `guardar`, `ayuda` | |

La dificultad empieza en `normal` y cambia la vida, el daño y cuántos enemigos salen con manías. En `auto` sube poco a
poco al derrotar enemigos y baja cuando tumban a alguien.

## Meter mano al código

Lo más fácil: los números de `data/*.json` (movimiento, especies, armas, habilidades, enemigos, manías, animales, dificultad y bloques). Sin programar.

| Carpeta | Qué hay |
|---|---|
| `internal/world` | bloques y generación del mundo |
| `internal/sim` | reglas del juego; las usan igual servidor y cliente |
| `internal/server` | partida, guardado y consola |
| `internal/netplay`, `internal/proto` | red del cliente y mensajes |
| `internal/client` | dibujo, teclado, ratón, táctil, mando y audio |
| `assets` | música y efectos de sonido |
| `internal/sound` | efectos generados por código, de respaldo |
| `cmd/monke`, `cmd/server` | el juego y el servidor |

`make test` pasa las pruebas. Más en [CONTRIBUTING.md](CONTRIBUTING.md).

## Próximamente

- Altares con oleadas y cofres, noches peligrosas, un huerto y el primer jefe: el Jaguar Sombra.
- Más adelante: una aldea en el árbol con misiones, más biomas, especies y armas, y mutaciones para los monos.
- En broma (o no), un cliente para Wii con homebrew.

## Licencia

Código bajo [MIT](LICENSE). Música y efectos de sonido CC0; autores en [CREDITS.md](CREDITS.md).
