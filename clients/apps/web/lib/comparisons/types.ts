export type Comparison = {
  name: string;
  category: "managed" | "framework";
  description: string;
  overview: string;
  sections: { title: string; body: string }[];
  sources: string[];
};
