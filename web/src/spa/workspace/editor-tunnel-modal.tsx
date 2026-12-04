import { Button } from "@/components/ui/button";
import type { EditorOpenPoll, EditorOpenProject } from "@/workspace/editor-tunnel";
import { editorOpenForProject, verificationUrlLabel } from "@/workspace/editor-tunnel";
import { Modal } from "@/workspace/modal";

const TITLES = {
  open: "The editor tunnel is ready",
  "device-code": "Finish the editor tunnel login",
  unavailable: "Can't open the editor",
} as const;

export function EditorTunnelModal({
  project,
  status,
  onOpen,
  onClose,
}: {
  project: EditorOpenProject;
  status: EditorOpenPoll | undefined;
  onOpen: (uri: string) => void;
  onClose: () => void;
}) {
  const decision = editorOpenForProject({ status, project });
  return (
    <Modal title={TITLES[decision.kind]} onClose={onClose} widthClass="w-[440px]">
      {decision.kind === "device-code" ? (
        <p
          className="text-xs leading-relaxed text-mid"
          data-testid="editor-tunnel-device-code"
        >
          The Machine is waiting for a one-time GitHub login. Enter{" "}
          <code className="select-all font-mono text-bright">
            {decision.deviceCode}
          </code>
          {decision.verificationUrl && (
            <>
              {" "}
              at{" "}
              <a
                href={decision.verificationUrl}
                target="_blank"
                rel="noreferrer"
                className="underline hover:text-bright"
              >
                {verificationUrlLabel(decision.verificationUrl)}
              </a>
            </>
          )}
          . This dialog follows the Machine and offers Open as soon as the tunnel is up.
        </p>
      ) : decision.kind === "open" ? (
        <p
          className="text-xs leading-relaxed text-mid"
          data-testid="editor-tunnel-ready"
        >
          The Machine reports its editor tunnel running. Open the Project in your local
          VS Code.
        </p>
      ) : (
        <p
          className="text-xs leading-relaxed text-mid"
          data-testid="editor-tunnel-reason"
        >
          {decision.reason}
        </p>
      )}
      <p className="text-[11px] leading-relaxed text-dim">
        ⌘O opens the Project in your local VS Code over the Machine's editor tunnel.
      </p>
      <div className="flex items-center gap-2.5 pt-1">
        <div className="flex-1" />
        <Button variant="quiet" onClick={onClose}>
          Close
        </Button>
        {decision.kind === "open" && (
          <Button
            variant="primary"
            data-testid="editor-tunnel-open"
            onClick={() => onOpen(decision.uri)}
          >
            Open
          </Button>
        )}
      </div>
    </Modal>
  );
}
