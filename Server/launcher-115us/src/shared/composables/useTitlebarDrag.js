import { isTauri } from "@tauri-apps/api/core";
import { getCurrentWindow } from "@tauri-apps/api/window";

const dragThreshold = 4;
const interactive = 'a, button, input, select, textarea, [data-tauri-drag-region="false"]';

export function useTitlebarDrag(onError) {
  let press = null;

  function stop(event) {
    if (press?.id === event.pointerId) press = null;
  }

  function pointerdown(event) {
    if (!isTauri() || !event.isPrimary || event.button !== 0 || event.target.closest(interactive)) return;
    press = { id: event.pointerId, x: event.clientX, y: event.clientY };
    event.currentTarget.setPointerCapture(event.pointerId);
  }

  function pointermove(event) {
    if (press?.id !== event.pointerId) return;
    if ((event.buttons & 1) === 0) {
      stop(event);
      return;
    }
    if (Math.hypot(event.clientX - press.x, event.clientY - press.y) < dragThreshold) return;

    stop(event);
    event.currentTarget.releasePointerCapture(event.pointerId);
    void getCurrentWindow().startDragging().catch(onError);
  }

  function dblclick(event) {
    if (!isTauri() || event.target.closest(interactive)) return;
    void getCurrentWindow().toggleMaximize().catch(onError);
  }

  return { pointerdown, pointermove, pointerup: stop, pointercancel: stop, lostpointercapture: stop, dblclick };
}
