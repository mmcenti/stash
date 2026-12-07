import { cp, mkdir, readdir, rm } from 'node:fs/promises';
const target = new URL('../apps/api/internal/webui/assets/', import.meta.url);
await mkdir(target, { recursive: true });
for (const file of await readdir(target)) if (file !== 'README.txt') await rm(new URL(file, target), { recursive: true, force: true });
await cp(new URL('../apps/web/build/', import.meta.url), target, { recursive: true });
