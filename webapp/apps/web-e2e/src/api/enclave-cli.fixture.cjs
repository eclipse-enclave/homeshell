// External Enclave CLI peer whose container state outlives attachments.
const fs = require('node:fs');
const path = require('node:path');
const { setTimeout: delay } = require('node:timers/promises');

const root = process.env.HOMESHELL_ENCLAVE_FIXTURE;
const args = process.argv.slice(2);
const fixturePath = (name) => path.join(root, name);
const containerPath = (name) => fixturePath(`container-${name}.json`);
const conversationPath = (name) => fixturePath(`conversation-${name}`);

function flag(name, fallback = '') {
  const index = args.indexOf(name);
  return index < 0 ? fallback : args[index + 1];
}

// The image inbox as Enclave resolves it for this run (enclave#230): the
// configured value (`image-inbox-on`), unless `--image-inbox[=false]` overrides
// it. Undefined for an Enclave before the inbox (`no-image-inbox`).
function imageInbox() {
  if (fs.existsSync(fixturePath('no-image-inbox'))) return undefined;
  if (args.includes('--image-inbox')) return { value: true, source: 'cli' };
  if (args.includes('--image-inbox=false'))
    return { value: false, source: 'cli' };
  const configured = fs.existsSync(fixturePath('image-inbox-on'));
  return { value: configured, source: configured ? 'global' : 'default' };
}

function readContainer(name) {
  try {
    return JSON.parse(fs.readFileSync(containerPath(name), 'utf8'));
  } catch (error) {
    if (error.code === 'ENOENT') return undefined;
    throw error;
  }
}

function saveContainer(container) {
  const destination = containerPath(container.name);
  const temporary = `${destination}.${process.pid}.tmp`;
  fs.writeFileSync(temporary, JSON.stringify(container));
  fs.renameSync(temporary, destination);
}

async function runSession() {
  if (args.includes('--session-monitor'))
    throw new Error('tmux monitor is forbidden');
  // External fault control: a continue that is still building its image.
  if (args[0] === 'continue' && fs.existsSync(fixturePath('block-continue'))) {
    fs.writeFileSync(fixturePath('continue-blocked'), '');
    while (fs.existsSync(fixturePath('block-continue'))) await delay(30);
  }
  if (!args.includes('--background')) throw new Error('must run in background');
  if (fs.existsSync(fixturePath('refuse-start'))) {
    throw new Error('refusing to mount sensitive host paths: fixture refusal');
  }
  const session = flag('--name');
  const name = session
    ? `enclave-codex-0123456789ab-${session}`
    : 'enclave-codex-0123456789ab';
  // Enclave keeps an agent's conversation per session name: a continue under a
  // name that never ran finds none, and the agent exits.
  const conversation = conversationPath(name);
  if (args[0] === 'continue' && !fs.existsSync(conversation)) {
    throw new Error(
      `container ${name} exited: No conversation found to continue`,
    );
  }
  fs.writeFileSync(conversation, '');
  const inbox = imageInbox();
  saveContainer({
    name,
    session,
    dir: process.cwd(),
    status: 'running',
    background: true,
    text: 'Ready',
    generation: Date.now(),
    // The options Enclave records for the container, as far as this peer models them.
    ...(inbox ? { options: { image_inbox: inbox.value } } : {}),
  });
  fs.writeFileSync(fixturePath(`gateway-${name}`), '');
  fs.rmSync(fixturePath(`attached-${name}`), { force: true });
  console.log(name);
}

async function listSessions() {
  // External fault control: a Docker query that started but cannot finish.
  if (fs.existsSync(fixturePath('block-inventory'))) {
    fs.writeFileSync(fixturePath('inventory-blocked'), '');
    while (fs.existsSync(fixturePath('block-inventory'))) await delay(30);
  }
  if (fs.existsSync(fixturePath('refuse-inventory')))
    throw new Error('Docker unavailable');
  const containers = [];
  for (const file of fs.readdirSync(root)) {
    if (!file.startsWith('container-') || !file.endsWith('.json')) continue;
    const container = readContainer(
      file.slice('container-'.length, -'.json'.length),
    );
    if (
      container &&
      (container.status === 'running' || args.includes('--all'))
    ) {
      containers.push({
        name: container.name,
        sessionName: container.session,
        tool: container.tool ?? 'codex',
        projectHash: '0123456789ab',
        createdAt: new Date(container.generation ?? 0).toISOString(),
        worktree: container.dir,
        projectDir: container.projectDir ?? container.dir,
        status: container.status,
        background: container.background ?? true,
        options: container.options,
      });
    }
  }
  console.log(JSON.stringify(containers));
}

// `enclave img import --session <container> --json -` (enclave#230): the image
// on stdin goes into the session's project inbox. A container has the inbox when
// its recorded options say so; without options, as its label says
// (`imageInboxLabel`), the way Enclave finds the inbox of a session whose
// provenance it cannot read. On failure stdout stays empty and stderr carries
// an `error:` line.
async function importImage() {
  const chunks = [];
  for await (const chunk of process.stdin) chunks.push(chunk);
  const image = Buffer.concat(chunks);
  const name = flag('--session');
  const container = readContainer(name);
  const fail = (message) => {
    console.error('ok: looking up the session');
    console.error(`error: ${message}`);
    process.exit(1);
  };
  if (!args.includes('--json') || !args.includes('-'))
    fail('the fixture imports only `--json -`');
  if (!container || container.status !== 'running')
    fail(`no running session matches "${name}"`);
  const hasInbox = container.options
    ? container.options.image_inbox === true
    : container.imageInboxLabel === true;
  if (!hasInbox)
    fail(
      `session "${container.session}" (${name}) has no image inbox; restart it with --image-inbox`,
    );
  let extension;
  if (image.subarray(0, 8).equals(Buffer.from('89504e470d0a1a0a', 'hex')))
    extension = 'png';
  else if (image.subarray(0, 3).equals(Buffer.from('ffd8ff', 'hex')))
    extension = 'jpg';
  else fail('stdin is not a PNG or JPEG image');
  const imports = fs.existsSync(fixturePath('imports'))
    ? fs.readFileSync(fixturePath('imports'), 'utf8').split('\n').length
    : 1;
  const file = `20261125T120000Z-${String(imports).padStart(8, '0')}.${extension}`;
  fs.appendFileSync(fixturePath('imports'), `${file}\n`);
  console.error(`ok: Imported host image for ${container.dir}`);
  console.log(
    JSON.stringify({
      schemaVersion: '1',
      kind: 'image-import',
      path: `/mnt/host-images/${file}`,
      project: { dir: container.projectDir ?? container.dir, hash: '0123456789ab' },
      session: { name, sessionName: container.session ?? '' },
    }),
  );
}

function extraTools() {
  if (!fs.existsSync(fixturePath('tools'))) return [];
  return fs.readFileSync(fixturePath('tools'), 'utf8').split('\n').filter(Boolean);
}

async function stopSession(name) {
  if (fs.existsSync(fixturePath(`block-stop-${name}`))) {
    fs.writeFileSync(fixturePath(`stop-blocked-${name}`), '');
    while (fs.existsSync(fixturePath(`block-stop-${name}`))) await delay(30);
  }
  fs.rmSync(containerPath(name), { force: true });
  fs.rmSync(fixturePath(`gateway-${name}`), { force: true });
}

async function attachSession(name) {
  if (!readContainer(name)) throw new Error('session missing');
  // Expose the bridge PID as an external peer can; no daemon records are read.
  fs.appendFileSync(fixturePath('attaches'), `${process.ppid}\n`);
  fs.writeFileSync(fixturePath(`attach-pid-${name}`), String(process.ppid));
  // External fault control: an agent that dies at startup, before drawing its UI.
  if (fs.existsSync(fixturePath('crash-on-start'))) {
    process.stdout.write('fatal: fixture crash\r\n');
    await delay(500);
    saveContainer({ ...readContainer(name), status: 'exited' });
    process.exit(1);
  }
  const attached = fixturePath(`attached-${name}`);
  if (!fs.existsSync(attached)) process.stdout.write('\x1b]0;✳ Codex\x07');
  fs.writeFileSync(attached, '');

  let lastText;
  let lastTitle;
  let pending = '';
  process.stdin.setRawMode(true);
  process.stdin.setEncoding('utf8');
  process.stdin.on('data', (chunk) => {
    // The agent's input, byte for byte, for a test to read what was typed.
    fs.appendFileSync(fixturePath(`input-${name}`), chunk);
    const container = readContainer(name);
    if (!container || container.status !== 'running') return;
    if (chunk.includes('\x1b[A')) {
      container.text = 'key:up';
      saveContainer(container);
      chunk = chunk.replaceAll('\x1b[A', '');
    }
    pending += chunk.replaceAll('\r', '\n');
    while (pending.includes('\n')) {
      const end = pending.indexOf('\n');
      const command = pending.slice(0, end);
      pending = pending.slice(end + 1);
      if (command === 'exit') container.status = 'exited';
      else container.text = `received: ${command}`;
      if (command === 'working') container.title = '⠋ Codex';
      if (command === 'ready') container.title = '✳ Codex';
      saveContainer(container);
    }
  });
  process.stdin.on('end', () => process.exit(0));
  while (true) {
    const container = readContainer(name);
    if (!container || container.status !== 'running') process.exit(0);
    if (container.title && container.title !== lastTitle) {
      process.stdout.write(`\x1b]0;${container.title}\x07`);
      lastTitle = container.title;
    }
    if (container.text !== lastText) {
      process.stdout.write(`\x1b[2J\x1b[H${container.text}\r\n`);
      lastText = container.text;
    }
    await delay(30);
  }
}

async function main() {
  fs.appendFileSync(fixturePath('calls'), `${JSON.stringify(args)}\n`);
  switch (args[0]) {
    case 'tools': {
      const extensions = [
        { name: 'codex', displayName: 'Codex', enabled: true, source: 'builtin' },
        {
          name: 'theia-next',
          displayName: 'Theia IDE (Next)',
          enabled: true,
          source: 'builtin',
        },
        // The tools a test lists in `tools`, one per line.
        ...extraTools().map((name) => ({
          name,
          displayName: name,
          enabled: true,
          source: 'builtin',
        })),
      ];
      // External control: `extension-tool` also lists a tool installed from an
      // extension (source `user`), with the source `enclave tools add` was given.
      if (fs.existsSync(fixturePath('extension-tool'))) {
        extensions.push({
          name: 'antigravity',
          displayName: 'Antigravity',
          enabled: true,
          source: 'user',
          managed: true,
          origin: { source: 'eclipse-enclave/enclave-extensions', commit: 'c5f26c6' },
        });
      }
      console.log(
        JSON.stringify({ schemaVersion: '1', kind: 'tool', extensions }),
      );
      break;
    }
    case 'config': {
      // `--pass-env +NAME` adds to the (here empty) configured list, as Enclave
      // does; `old-pass-env` keeps the "+" as an Enclave before #181 did.
      const literal = fs.existsSync(fixturePath('old-pass-env'));
      const passEnv = args.flatMap((arg, i) =>
        arg === '--pass-env'
          ? [literal ? args[i + 1] : args[i + 1].replace(/^\+/, '')]
          : [],
      );
      const options = {};
      if (passEnv.length)
        options.pass_env = { kind: 'string_slice', value: passEnv };
      const inbox = imageInbox();
      if (inbox) options.image_inbox = { kind: 'bool', ...inbox };
      // External control: `default-tool` holds the tool Enclave's config selects
      // (its `tool` key), which `config` reports when asked without --tool.
      const selected = fs.existsSync(fixturePath('default-tool'))
        ? fs.readFileSync(fixturePath('default-tool'), 'utf8').trim()
        : null;
      console.log(
        JSON.stringify({
          schemaVersion: '1',
          kind: 'config',
          tool: {
            name: args.includes('--tool') ? flag('--tool') : selected,
            source: selected ? 'global' : 'default',
          },
          options,
          valid: true,
        }),
      );
      break;
    }
    case 'features':
      console.log(
        JSON.stringify({ schemaVersion: '1', kind: 'feature', extensions: [] }),
      );
      break;
    case 'run':
    case 'continue':
      await runSession();
      break;
    case 'ps':
      await listSessions();
      break;
    case 'stop':
      await stopSession(args[1]);
      break;
    case 'attach':
      await attachSession(args[1]);
      break;
    case 'theia':
    case 'theia-next':
      // Opens the host IDE on a container; the call log records it.
      if (!readContainer(args[1])) throw new Error('session missing');
      break;
    case 'img':
      if (args[1] !== 'import') throw new Error(`unsupported operation: img ${args[1]}`);
      await importImage();
      break;
    default:
      throw new Error(`unsupported operation: ${args[0]}`);
  }
}

main().catch((error) => {
  console.error(error.message);
  process.exit(1);
});
