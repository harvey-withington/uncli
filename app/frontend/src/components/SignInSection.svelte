<script lang="ts">
  import { useApp } from '../lib/context'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { namesOf } from '@goodegg/uncli-chat/lib/api'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import CodeSignIn from '@goodegg/uncli-chat/components/CodeSignIn.svelte'

  // The phone's Settings → the PC's sign-ins (decisions 0034, 0051): each
  // provider's CLI, the account it's signed in with there, and signing it in
  // by link, for when that expires while you're away from the PC. A CLI that
  // can't, says what to do at the PC. The rest of AI Providers (versions,
  // installs, plugins) stays there.
  const app = useApp()
  const providers = $derived((app.boot?.providers ?? []).filter(p => !p.plugin || (p.plugin.enabled && !p.plugin.error)))
</script>

{#each providers as provider (provider.id)}
  {@const names = namesOf(provider)}
  {@const status = app.statusOf(provider.id)}
  <section id="settings-signin-{provider.id}" aria-labelledby="signin-{provider.id}">
    <h3 id="signin-{provider.id}">{t('mobile.signIn', names)}</h3>
    {#if !status?.installed}
      <p class="muted">{t('mobile.notInstalled', names)}</p>
    {:else}
      <p class="muted">
        {#if status.loggedIn}<Icon name="check" size={14} />{/if}
        {status.email
          ? t('settings.signedIn', { email: status.email, plan: status.subscription ?? '' })
          : t(status.loggedIn ? 'settings.signedInElsewhere' : 'settings.notSignedIn', names)}
      </p>
      {#if provider.signIn === 'link' || provider.signIn === 'device'}
        {#if status.loggedIn}<p class="muted small">{t('settings.signInAgain.hint', names)}</p>{/if}
        <CodeSignIn provider={provider.id} label={t(status.loggedIn ? 'settings.signInAgain.link' : 'setup.signin.button')} primary={!status.loggedIn} />
      {:else}
        <p class="muted small">{t('mobile.signInAtPC', names)}</p>
      {/if}
    {/if}
  </section>
{/each}

<style>
  section + section {
    margin-top: var(--space-4);
    padding-top: var(--space-4);
    border-top: 1px solid var(--border);
  }
  h3 {
    margin: 0 0 var(--space-2);
    font-size: var(--text-md);
  }
  .muted {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin: 0 0 var(--space-2);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .small {
    font-size: var(--text-xs);
  }
</style>
