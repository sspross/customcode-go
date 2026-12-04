import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

interface MarkdownNode {
  type: string;
  url?: string;
  alt?: string | null;
  value?: string;
  children?: MarkdownNode[];
}

const LINK_TYPES = ["link", "linkReference"];

function imageAsText(image: MarkdownNode, fallback: string): MarkdownNode {
  return { type: "text", value: image.alt || fallback };
}

function withoutImages(node: MarkdownNode, insideLink: boolean): MarkdownNode {
  if (node.type === "image") {
    const address = node.url ?? "";
    if (insideLink) return imageAsText(node, address);
    return { ...node, type: "link", children: [imageAsText(node, address)] };
  }
  if (node.type === "imageReference") {
    if (insideLink) return imageAsText(node, "image");
    return { ...node, type: "linkReference", children: [imageAsText(node, "image")] };
  }
  if (!node.children) return node;
  const linked = insideLink || LINK_TYPES.includes(node.type);
  return {
    ...node,
    children: node.children.map((child) => withoutImages(child, linked)),
  };
}

function imagesAsLinks() {
  return (tree: MarkdownNode) => {
    tree.children = tree.children?.map((child) => withoutImages(child, false));
  };
}

export function MarkdownPreview({ text }: { text: string }) {
  return (
    <div className="notebook-markdown" data-testid="notebook-preview">
      <Markdown
        remarkPlugins={[remarkGfm, imagesAsLinks]}
        disallowedElements={["img"]}
        components={{
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noreferrer noopener">
              {children}
            </a>
          ),
        }}
      >
        {text}
      </Markdown>
    </div>
  );
}
