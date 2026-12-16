import { mkdirSync, readdirSync } from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const backend = path.join(root, 'backend');
const operation = process.argv[2];

function run(command, args, cwd) {
  const result = spawnSync(command, args, { cwd, stdio: 'inherit' });
  if (result.error) {
    console.error('Could not run ' + command + ': ' + result.error.message);
    process.exit(1);
  }
  process.exit(result.status ?? 1);
}

function listGoFiles(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const fullPath = path.join(directory, entry.name);
    return entry.isDirectory()
      ? listGoFiles(fullPath)
      : entry.name.endsWith('.go')
        ? [fullPath]
        : [];
  });
}

function checkGoFormat() {
  const result = spawnSync('gofmt', ['-l', ...listGoFiles(backend)], {
    cwd: backend,
    encoding: 'utf8',
  });
  if (result.error) {
    console.error('Could not run gofmt: ' + result.error.message);
    process.exit(1);
  }
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
  if (result.stdout.trim()) {
    console.error('Go files need gofmt:\n' + result.stdout.trim());
    process.exit(1);
  }
}

switch (operation) {
  case 'run':
    run('go', ['run', './cmd/server'], backend);
    break;
  case 'test':
    run('go', ['test', './...'], backend);
    break;
  case 'vet':
    run('go', ['vet', './...'], backend);
    break;
  case 'fmt':
    run('gofmt', ['-w', ...listGoFiles(backend)], backend);
    break;
  case 'fmt:check':
    checkGoFormat();
    break;
  case 'build': {
    const outputDirectory = path.join(backend, 'bin');
    mkdirSync(outputDirectory, { recursive: true });
    const executable = process.platform === 'win32' ? 'devpulse.exe' : 'devpulse';
    run('go', ['build', '-o', path.join(outputDirectory, executable), './cmd/server'], backend);
    break;
  }
  default:
    console.error('Usage: node scripts/go-tool.mjs <run|test|vet|fmt|fmt:check|build>');
    process.exit(2);
}
