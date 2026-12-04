import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";

export function MarkdownPreview({ text }: { text: string }) {
  return (
    <div className="notebook-markdown" data-testid="notebook-preview">
      <Markdown
        remarkPlugins={[remarkGfm]}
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
