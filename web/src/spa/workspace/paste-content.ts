export interface ClipboardItemLike {
  readonly types: readonly string[];
  getType(type: string): Promise<Blob>;
}

export interface PasteContent {
  files: File[];
  text: string;
}

export async function extractPasteContent(
  items: readonly ClipboardItemLike[],
): Promise<PasteContent> {
  const files: File[] = [];
  const textParts: string[] = [];
  for (const item of items) {
    const imageType = item.types.find((type) => type.startsWith("image/"));
    if (imageType) {
      const blob = await item.getType(imageType);
      files.push(new File([blob], "", { type: imageType }));
    } else if (item.types.includes("text/plain")) {
      textParts.push(await (await item.getType("text/plain")).text());
    }
  }
  return { files, text: textParts.join("") };
}
