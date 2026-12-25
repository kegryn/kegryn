export const covers = {
  x: { width: 1500, height: 500 },
  linkedin: { width: 1128, height: 191 },
  github: { width: 1280, height: 640 },
} as const;

export const pages = {
  home: { title: "Voice agents. Authorized by design.", description: "The runtime for voice agents that take action." },
  architecture: { title: "Architecture", description: "Connect telephony, intelligence and business systems." },
  security: { title: "Security", description: "Trust the policy, not the model." },
  pricing: { title: "Pricing", description: "Pay for the infrastructure you use." },
  brand: { title: "Brand", description: "Our visual identity and design language." },
  blog: { title: "Blog", description: "Engineering and product updates." },
  changelog: { title: "Changelog", description: "What's new at Kegryn." },
  compare: { title: "Compare", description: "Compare voice runtimes." },
  benchmarks: { title: "Benchmarks", description: "Measuring voice runtime performance." },
  about: { title: "About Kegryn", description: "Building infrastructure for the autonomous era." },
} as const;
