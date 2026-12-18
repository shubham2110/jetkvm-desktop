// Walk one pixel at a time, staying inside the target display.
let x = Math.floor(screen.width / 2);
let y = Math.floor(screen.height / 2);
function step(value, size) {
  return Math.max(0, Math.min(size - 1, value + (Math.random() < 0.5 ? -1 : 1)));
}
while (true) {
  x = step(x, screen.width);
  y = step(y, screen.height);
  mouse.move(x, y);
  sleep(200);
}
