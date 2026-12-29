# Install Traction in a project

1. `list_projects` gives the project's `public_write_key`. Without a project, `create_project`.
2. Load the script once on every page, inside `<head>`. The key is public and can only write events:

```html
<script defer src="{{host}}/sdk.js" data-key="PUBLIC_WRITE_KEY"></script>
```

   Next.js App Router: `app/layout.tsx`, with `next/script`. Vite, Vue or plain HTML: `index.html`. Nuxt: `app.head.script`. SvelteKit: `src/app.html`. Astro: the shared layout. Skip this if a file already loads `/sdk.js`.
3. Page views need no code. Record the 3 to 5 actions that matter most, each where it succeeds:

```js
window.traction?.capture('signup_completed', { plan: 'pro' })
```

   Name events in the past, in snake_case, and use one name for one thing. Put details in properties, never in the name.
4. After sign-in: `window.traction?.identify(user.id, { email: user.email })`. After sign-out: `window.traction?.reset()`.
5. On a server, use the Node SDK (`{{host}}/sdk/node.tgz`) or the Go one (`{{host}}/sdk/traction.go`). They need a secret key: the person copies it from the project's settings into the server's own secrets. Never write a secret key in the code.
6. Coming from PostHog: keep `posthog-js`, and change the key and `api_host` to `{{host}}`.
7. Open a page, then check with `list_events`. Write what each event means with `update_event_definition`.
