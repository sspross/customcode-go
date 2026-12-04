import { useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { useEscapeKey } from "@/hooks/use-escape-key";
import { type DragOffset, draggedOffset } from "@/workspace/dictation-drag";

interface DictationSheetProps {
  textareaRef: React.Ref<HTMLTextAreaElement>;
  onPaste: (text: string, submit: boolean) => void;
  onClose: () => void;
}

interface DragStart {
  pointerId: number;
  x: number;
  y: number;
  offset: DragOffset;
}

export function DictationSheet({ textareaRef, onPaste, onClose }: DictationSheetProps) {
  const [text, setText] = useState("");
  const [offset, setOffset] = useState<DragOffset>({ x: 0, y: 0 });
  const dragStart = useRef<DragStart | null>(null);
  useEscapeKey(onClose);
  const empty = text.length === 0;

  const onHandlePointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    event.preventDefault();
    event.currentTarget.setPointerCapture?.(event.pointerId);
    dragStart.current = {
      pointerId: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      offset,
    };
  };
  const onHandlePointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    const start = dragStart.current;
    if (!start || start.pointerId !== event.pointerId) return;
    setOffset(
      draggedOffset(start.offset, {
        x: event.clientX - start.x,
        y: event.clientY - start.y,
      }),
    );
  };
  const endDrag = () => {
    dragStart.current = null;
  };

  const keepDragOff = (event: React.PointerEvent) => event.stopPropagation();

  return (
    <div
      role="dialog"
      aria-label="Write or dictate"
      data-testid="dictation-sheet"
      className="fixed inset-x-2 z-50 mx-auto flex max-w-[640px] flex-col gap-1.5 rounded-lg border border-edge bg-surface p-1.5 shadow-[0_8px_24px_rgba(0,0,0,.4)]"
      style={{
        top: "calc(0.5rem + var(--safe-area-top))",
        transform: `translate(${offset.x}px, ${offset.y}px)`,
      }}
    >
      <div
        data-testid="dictation-drag-handle"
        onPointerDown={onHandlePointerDown}
        onPointerMove={onHandlePointerMove}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        className="flex flex-none cursor-grab touch-none select-none items-center gap-1"
      >
        <span aria-hidden="true" className="flex-1 px-1 text-[13px] text-dim">
          ⠿
        </span>
        <Button
          variant="quiet"
          className="h-7 px-2"
          disabled={empty}
          onPointerDown={keepDragOff}
          onClick={() => setText("")}
        >
          Clear
        </Button>
        <Button
          className="h-7 px-2"
          disabled={empty}
          data-testid="dictation-paste"
          onPointerDown={keepDragOff}
          onClick={() => onPaste(text, false)}
        >
          Paste
        </Button>
        <Button
          variant="primary"
          className="h-7 px-2"
          disabled={empty}
          data-testid="dictation-paste-submit"
          onPointerDown={keepDragOff}
          onClick={() => onPaste(text, true)}
        >
          Paste ⏎
        </Button>
        <button
          type="button"
          onPointerDown={keepDragOff}
          onClick={onClose}
          aria-label="Close"
          data-testid="dictation-close"
          className="flex h-7 w-7 flex-none items-center justify-center rounded-md text-[13px] leading-none text-dim hover:bg-hover hover:text-bright"
        >
          ✕
        </button>
      </div>
      <textarea
        ref={textareaRef}
        value={text}
        rows={3}
        onChange={(event) => setText(event.target.value)}
        placeholder="Type or dictate…"
        aria-label="Text to paste into the terminal"
        data-testid="dictation-text"
        className="max-h-[40dvh] resize-y rounded-md border border-edge bg-pane px-2 py-1.5 text-base leading-snug text-bright outline-none focus:border-primary-edge"
      />
    </div>
  );
}
