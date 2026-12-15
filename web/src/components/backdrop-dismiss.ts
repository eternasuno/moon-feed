export function backdropDismiss(dismiss: () => void) {
  let pressedBackdrop = false;

  return {
    onPointerDown(event: PointerEvent) {
      pressedBackdrop = event.target === event.currentTarget;
    },
    onClick(event: MouseEvent) {
      const clickedBackdrop =
        pressedBackdrop && event.target === event.currentTarget;
      pressedBackdrop = false;
      if (clickedBackdrop) dismiss();
    },
  };
}
