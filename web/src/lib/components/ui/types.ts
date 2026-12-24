import type { Component } from 'svelte';
import type { LucideProps } from '@lucide/svelte';

/** Any lucide icon: `import { Plus } from '@lucide/svelte'`. */
export type IconComponent = Component<LucideProps>;

export type Size = 'sm' | 'md' | 'lg';
export type Tone = 'neutral' | 'accent' | 'success' | 'warning' | 'danger' | 'info';
