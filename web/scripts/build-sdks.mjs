// Packs the SDKs into the dashboard's build, so a Traction server hands out
// the ones that match it: /sdk/react.tgz, /sdk/node.tgz and /sdk/traction.go.
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';
import { build } from 'esbuild';

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const sdk = resolve(web, '../sdk');
const out = resolve(web, '../internal/webembed/dist/sdk');
const tmp = mkdtempSync(join(tmpdir(), 'traction-sdk-'));

try {
  mkdirSync(out, { recursive: true });
  await pack('react', 'react.tgz', ['index.tsx', 'server.ts'], ['esm']);
  await pack('typescript', 'node.tgz', ['index.ts'], ['esm', 'cjs']);
  cpSync(join(sdk, 'go/traction.go'), join(out, 'traction.go'));
} finally {
  rmSync(tmp, { recursive: true, force: true });
}

async function pack(name, file, entries, formats) {
  const src = join(sdk, name);
  const pkg = join(tmp, name);
  const dist = join(pkg, 'dist');
  for (const format of formats) {
    await build({
      entryPoints: entries.map((e) => join(src, 'src', e)),
      outdir: dist,
      outExtension: { '.js': format === 'cjs' ? '.cjs' : '.js' },
      bundle: true,
      splitting: false,
      packages: 'external',
      format,
      jsx: 'automatic',
      platform: 'neutral',
      target: 'es2022',
      logLevel: 'warning',
    });
  }
  // The types, checked with the dashboard's TypeScript and React.
  const config = join(tmp, `${name}.tsconfig.json`);
  const modules = join(web, 'node_modules').replaceAll('\\', '/');
  writeFileSync(
    config,
    JSON.stringify({
      extends: join(src, 'tsconfig.json').replaceAll('\\', '/'),
      compilerOptions: {
        declaration: true, emitDeclarationOnly: true, noEmit: false, outDir: dist.replaceAll('\\', '/'), rootDir: join(src, 'src').replaceAll('\\', '/'),
        types: [], paths: { react: [`${modules}/@types/react`], 'react/jsx-runtime': [`${modules}/@types/react/jsx-runtime`] },
      },
      include: [`${join(src, 'src').replaceAll('\\', '/')}/**/*`],
    })
  );
  execFileSync(process.execPath, [join(web, 'node_modules/typescript/bin/tsc'), '-p', config], { stdio: 'inherit' });
  if (formats.includes('cjs')) for (const f of readdirSync(dist)) if (f.endsWith('.d.ts')) cpSync(join(dist, f), join(dist, f.replace('.d.ts', '.d.cts')));
  for (const f of ['package.json', 'README.md']) cpSync(join(src, f), join(pkg, f));
  // Scripts and build tools mean nothing to who installs it.
  const manifest = JSON.parse(readFileSync(join(pkg, 'package.json'), 'utf8'));
  delete manifest.scripts;
  delete manifest.devDependencies;
  writeFileSync(join(pkg, 'package.json'), JSON.stringify(manifest, null, 2) + '\n');
  writeFileSync(join(out, file), gzipSync(tar(pkg), { level: 9 }));
  console.log(`sdk/${file}`);
}

/** A tar of dir under package/, as npm wants it. Same input, same bytes. */
function tar(dir) {
  const blocks = [];
  const files = readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((e) => e.isFile())
    .map((e) => join(e.parentPath, e.name))
    .sort();
  for (const f of files) {
    const body = readFileSync(f);
    const h = Buffer.alloc(512);
    h.write(`package/${relative(dir, f).replaceAll('\\', '/')}`, 0, 100);
    h.write('0000644\0', 100);
    h.write('0000000\0', 108);
    h.write('0000000\0', 116);
    h.write(body.length.toString(8).padStart(11, '0') + '\0', 124);
    h.write('00000000000\0', 136);
    h.write('        ', 148);
    h.write('0', 156);
    h.write('ustar\x0000', 257);
    let sum = 0;
    for (const b of h) sum += b;
    h.write(sum.toString(8).padStart(6, '0') + '\0 ', 148);
    blocks.push(h, body, Buffer.alloc((512 - (body.length % 512)) % 512));
  }
  blocks.push(Buffer.alloc(1024));
  return Buffer.concat(blocks);
}
