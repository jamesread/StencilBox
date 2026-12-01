// Starts the StencilBox service with -configdir and runs mocha.

import { spawn } from 'node:child_process'
import { cpSync, existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import waitOn from 'wait-on'

const __dirname = dirname(fileURLToPath(import.meta.url))
const repoRoot = join(__dirname, '..')
const fixturesDir = join(__dirname, 'fixtures')
const serviceBin = join(repoRoot, 'service', 'StencilBox')
const frontendDist = join(repoRoot, 'frontend', 'dist')
const testPort = process.env.STENCILBOX_TEST_PORT || process.env.PORT || '18080'
const baseUrl = process.env.STENCILBOX_BASE_URL || `http://localhost:${testPort}`

async function main() {
  if (!existsSync(serviceBin)) {
    throw new Error(`StencilBox binary not found at ${serviceBin}. Run "make service" from the repository root first.`)
  }

  if (!existsSync(join(frontendDist, 'index.html'))) {
    throw new Error(`Frontend build not found at ${frontendDist}. Run "make frontend" from the repository root first.`)
  }

  // A throwaway config directory per run: a fresh database (so the default admin/admin
  // account always exists), a copy of the fixture build configs, and somewhere for built
  // sites and build history. Tests that create or edit files never touch the repository.
  const runDir = mkdtempSync(join(tmpdir(), 'stencilbox-it-'))
  process.on('exit', () => rmSync(runDir, { recursive: true, force: true }))
  cpSync(join(fixturesDir, 'config.yaml'), join(runDir, 'config.yaml'))
  cpSync(join(fixturesDir, 'buildconfigs'), join(runDir, 'buildconfigs'), { recursive: true })

  const env = {
    ...process.env,
    PORT: testPort,
    STENCILBOX_DB_PATH: join(runDir, 'stencilbox.db'),
    STENCILBOX_OUTPUT_DIR: join(runDir, 'output'),
    STENCILBOX_STATE_DIR: runDir,
  }

  const child = spawn(serviceBin, ['-configdir', runDir], {
    cwd: join(repoRoot, 'service'),
    env,
    stdio: ['ignore', 'inherit', 'inherit'],
  })

  try {
    await waitOn({
      resources: [`http-get://${new URL(baseUrl).host}/webui/`],
      timeout: 30000,
      validateStatus: (status) => status >= 200 && status < 500,
    })

    const mocha = spawn(
      'npx',
      ['mocha', '--timeout', '30000', 'tests/**/*.spec.js'],
      {
        cwd: __dirname,
        env: {
          ...env,
          STENCILBOX_BASE_URL: baseUrl,
        },
        stdio: 'inherit',
      },
    )

    const code = await new Promise((resolve) => mocha.on('close', resolve))
    child.kill('SIGTERM')
    process.exit(code ?? 1)
  } catch (err) {
    child.kill('SIGTERM')
    throw err
  }
}

main().catch((err) => {
  console.error(err)
  process.exit(1)
})
