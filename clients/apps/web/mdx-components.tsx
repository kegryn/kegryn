import type { MDXComponents } from "mdx/types";

export function useMDXComponents(): MDXComponents {
  return {
    table: (props) => (
      <div className="overflow-x-auto rounded-lg border">
        <table
          className="w-full text-left text-sm [&_td]:border-b [&_td]:p-3 [&_th]:border-b [&_th]:p-3"
          {...props}
        />
      </div>
    ),
  };
}
