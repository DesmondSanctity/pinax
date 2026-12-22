import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

const docs = defineCollection({
  loader: glob({ pattern: '**/*.mdx', base: './src/content/docs' }),
  schema: z.object({
    title: z.string(),
    description: z.string().optional(),
    section: z.enum(['guides', 'reference', 'clients']).default('guides'),
    order: z.number().int().nonnegative().default(0),
  }),
});

export const collections = { docs };
