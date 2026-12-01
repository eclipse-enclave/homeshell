import { type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { expect, test } from '../fixtures';
import { settingsSaved, withSettingsLock } from '../settings-lock';
import { openWorkstreamCard } from './workstream-helpers';

/**
 * Settings → Sessions & agents → Default agent picks the session option the New
 * session form opens on, from the options the daemon offers. Each test holds the
 * settings lock, starts from a document it writes and puts the old one back.
 */

interface DefaultAgent {
  value: string;
  useLastUsed: boolean;
  lastUsed?: string;
}

interface SettingsDoc {
  sessions: { defaultAgent: DefaultAgent };
}

async function withDefaultAgent(
  request: APIRequestContext,
  defaultAgent: DefaultAgent,
  run: () => Promise<void>,
) {
  await withSettingsLock(async () => {
    const before = (await (await request.get('/api/settings')).json()) as SettingsDoc;
    const next = structuredClone(before);
    next.sessions.defaultAgent = defaultAgent;
    expect((await request.put('/api/settings', { data: next })).status()).toBe(200);
    try {
      await run();
    } finally {
      expect((await request.put('/api/settings', { data: before })).status()).toBe(200);
    }
  });
}

/** Opens the card's New session form. */
async function openNewSession(card: Locator) {
  await card.getByRole('button', { name: 'New session' }).click();
  return card.getByRole('form', { name: 'New session' });
}

const agentPill = (form: Locator, name: string) =>
  form.getByRole('radiogroup', { name: 'Agent' }).getByRole('radio', { name, exact: true });

async function openSessionsSettings(page: Page) {
  await page.getByRole('button', { name: 'Settings' }).click();
  await page
    .getByRole('navigation', { name: 'Settings categories' })
    .getByRole('button', { name: 'Sessions & agents' })
    .click();
}

test('the default agent chosen in Settings is preselected in New session', async ({
  page,
  request,
}) => {
  await withDefaultAgent(request, { value: '', useLastUsed: false }, async () => {
    const { card } = await openWorkstreamCard(page, request, 'hs-ui-agent-', 'agent', 0);

    // Without a default, the form opens on the first option, saying nothing.
    let form = await openNewSession(card);
    await expect(agentPill(form, 'Claude Code')).toHaveAttribute('aria-checked', 'true');
    await expect(form.getByText('Your default agent, from Settings')).toHaveCount(0);
    await form.getByRole('button', { name: 'Cancel' }).click();

    await openSessionsSettings(page);
    const select = page.getByLabel('Default agent');
    // The options the daemon offers, not a fixed list, under their provider's name.
    await expect(select.getByRole('option', { name: 'OpenCode' })).toHaveCount(1);
    await expect(
      select.locator('optgroup[label="Fake Provider"] > option', { hasText: 'OpenCode' }),
    ).toHaveCount(1);
    const saved = settingsSaved<SettingsDoc>(
      page,
      (doc) => doc.sessions.defaultAgent.value === 'fake/opencode',
    );
    await select.selectOption('fake/opencode');
    await saved;
    await page.getByRole('button', { name: 'Close' }).click();

    form = await openNewSession(card);
    await expect(agentPill(form, 'OpenCode')).toHaveAttribute('aria-checked', 'true');
    await expect(form.getByText('Your default agent, from Settings')).toBeVisible();
  });
});

test('with Last used, New session opens on the option started last', async ({
  page,
  request,
}) => {
  await withDefaultAgent(request, { value: '', useLastUsed: true }, async () => {
    const { card } = await openWorkstreamCard(page, request, 'hs-ui-agent-', 'last', 0);

    let form = await openNewSession(card);
    await agentPill(form, 'Codex').click();
    const saved = settingsSaved<SettingsDoc>(
      page,
      (doc) => doc.sessions.defaultAgent.lastUsed === 'fake/codex',
    );
    await form.getByRole('button', { name: 'Start session' }).click();
    await saved;
    await expect(form).toHaveCount(0);

    form = await openNewSession(card);
    await expect(agentPill(form, 'Codex')).toHaveAttribute('aria-checked', 'true');
    await expect(form.getByText('Last used')).toBeVisible();
  });
});
