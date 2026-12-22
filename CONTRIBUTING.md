# Colaborar

1. Haz un fork y una rama para tu cambio.
2. `make test` debe pasar, y `gofmt -l .` no debe mostrar nada.
3. Abre un pull request contando qué cambia y cómo lo has probado.

Buenos primeros cambios: ajustar números en `data/`, añadir un arma o un enemigo, o mejorar un dibujo.

Dos reglas para no romper partidas guardadas: los bloques nuevos van justo antes de `NumTiles`, y las
armas, enemigos y habilidades nuevas, al final de su lista.

Música, sonidos o arte de otros: solo CC0 o una licencia compatible, y siempre apuntados en `CREDITS.md`.
