export type ComparisonRow = {
  label: string;
  kegryn: string;
  competitor: string;
};

export type ComparisonSection = {
  title: string;
  body: string;
};

export type Comparison = {
  name: string;
  category: "managed" | "framework";
  description: string;
  overview: string;
  rows: ComparisonRow[];
  sections: ComparisonSection[];
  sources: string[];
};
