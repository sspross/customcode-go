const INTRODUCER = [0x1b, 0x5d, 0x35, 0x32, 0x3b];

const ESC = 0x1b;
const BEL = 0x07;
const BACKSLASH = 0x5c;

const MAX_PAYLOAD_CHARS = 1 << 20;

function decodePayload(payload: string): string | null {
  const separator = payload.indexOf(";");
  if (separator === -1) return null;

  const data = payload.slice(separator + 1);
  const isClipboardReadRequest = data === "?";
  if (data === "" || isClipboardReadRequest) return null;

  try {
    const utf8Bytes = Uint8Array.from(atob(data), (byteChar) => byteChar.charCodeAt(0));
    return new TextDecoder().decode(utf8Bytes);
  } catch {
    return null;
  }
}

export function createOsc52Scanner(
  onCopy: (text: string) => void,
): (chunk: Uint8Array) => void {
  let matched = 0;
  let payload: string | null = null;
  let escaped = false;

  const reset = (byte: number) => {
    payload = null;
    escaped = false;
    matched = byte === INTRODUCER[0] ? 1 : 0;
  };

  return (chunk: Uint8Array) => {
    for (const byte of chunk) {
      if (payload === null) {
        if (byte === INTRODUCER[matched]) {
          matched += 1;
          if (matched === INTRODUCER.length) payload = "";
        } else {
          matched = byte === INTRODUCER[0] ? 1 : 0;
        }
        continue;
      }

      if (escaped) {
        escaped = false;
        if (byte === BACKSLASH) {
          const text = decodePayload(payload);
          reset(0);
          if (text !== null) onCopy(text);
          continue;
        }
        reset(byte);
        continue;
      }

      if (byte === BEL) {
        const text = decodePayload(payload);
        reset(0);
        if (text !== null) onCopy(text);
        continue;
      }

      if (byte === ESC) {
        escaped = true;
        continue;
      }

      payload += String.fromCharCode(byte);
      if (payload.length > MAX_PAYLOAD_CHARS) reset(0);
    }
  };
}
