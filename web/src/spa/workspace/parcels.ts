import type { ParcelStatus } from "@/api/types";
import { relativeTime } from "@/lib/relative-time";
import { formatSize } from "@/workspace/config-tree";

export interface ParcelRow {
  id: string;
  filename: string;
  size: string;
  age: string;
  href: string;
  title: string;
  pdf: ParcelPdfRequest | null;
  terminalId: number;
}

export function parcelDownloadHref(parcelId: string): string {
  return `/api/parcels/${encodeURIComponent(parcelId)}/download`;
}

export interface ParcelPdfRequest {
  parcelId: string;
  href: string;
  downloadName: string;
}

export function parcelPdfHref(parcelId: string): string {
  return `/api/parcels/${encodeURIComponent(parcelId)}/pdf`;
}

const MARKDOWN_EXTENSIONS = [".md", ".markdown"];

export function isMarkdownFilename(filename: string): boolean {
  const name = filename.toLowerCase();
  return MARKDOWN_EXTENSIONS.some(
    (extension) => name.length > extension.length && name.endsWith(extension),
  );
}

function parcelPdfName(filename: string): string {
  return `${filename.slice(0, filename.lastIndexOf("."))}.pdf`;
}

function parcelPdfRequest(parcel: ParcelStatus): ParcelPdfRequest | null {
  if (!isMarkdownFilename(parcel.filename)) return null;
  return {
    parcelId: parcel.id,
    href: parcelPdfHref(parcel.id),
    downloadName: parcelPdfName(parcel.filename),
  };
}

function stampMs(iso: string): number | null {
  const parsed = Date.parse(iso);
  return Number.isNaN(parsed) ? null : parsed;
}

export function parcelRows(
  parcels: Record<string, ParcelStatus> | undefined,
  projectId: number,
): ParcelRow[] {
  if (!parcels) return [];
  const mine = Object.values(parcels).filter(
    (parcel) => parcel.project_id === projectId,
  );
  mine.sort((a, b) => {
    const stampA = stampMs(a.created_at);
    const stampB = stampMs(b.created_at);
    if (stampA !== stampB) {
      if (stampA == null) return 1;
      if (stampB == null) return -1;
      return stampB - stampA;
    }
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });
  return mine.map(parcelRow);
}

function parcelRow(parcel: ParcelStatus): ParcelRow {
  const size = formatSize(parcel.size_bytes);
  const age = stampMs(parcel.created_at) == null ? "" : relativeTime(parcel.created_at);
  return {
    id: parcel.id,
    filename: parcel.filename,
    size,
    age,
    href: parcelDownloadHref(parcel.id),
    title: [parcel.filename, size, age, "click to download"]
      .filter((field) => field !== "")
      .join(" · "),
    pdf: parcelPdfRequest(parcel),
    terminalId: parcel.terminal_id,
  };
}

export function parcelsWaitingLabel(count: number): string | null {
  if (count <= 0) return null;
  return `${count} ${count === 1 ? "Parcel" : "Parcels"} waiting`;
}
