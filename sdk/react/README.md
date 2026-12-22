# @traction/react

Traction for React and Next.js: analytics, feature flags and experiments.

## Install

Your Traction server hands out the SDK that matches it. Keep the file in your repository, so your builds don't depend on the server:

```bash
curl --create-dirs -o vendor/traction-react.tgz https://analytics.example.com/sdk/react.tgz
npm install ./vendor/traction-react.tgz
```

## Use

```tsx
import { TractionProvider } from '@traction/react';

<TractionProvider
  host="https://analytics.example.com"
  apiKey="pk_..."
  distinctId={user?.id}
  userProps={user && { plan: user.plan }}
>
  <App />
</TractionProvider>
```

The provider loads the browser script and counts pageviews, so the page needs no script tag. Giving it a `distinctId` identifies the person; taking it away signs them out.

```tsx
import { FeatureGate, useFeatureFlag, useTraction } from '@traction/react';

function Checkout() {
  const traction = useTraction();
  const enabled = useFeatureFlag('new-checkout');
  return <button onClick={() => traction.capture('order_paid', { total: 49 })}>{enabled ? 'Pay now' : 'Buy'}</button>;
}

<FeatureGate flag="new-editor" fallback={<OldEditor />}>
  <NewEditor />
</FeatureGate>
```

| Hook | Gives you |
| --- | --- |
| `useTraction()` | `capture`, `identify`, `group`, `register`, `reset`, `captureException`, `optIn`, `optOut` and the flags |
| `useFeatureFlag(key, default?)` | Whether the flag is on |
| `useFeatureFlagVariant(key, default?)` | The value of a flag with more than two answers |
| `useFeatureFlagPayload(key)` | The data attached to the variant |

## Consent and private pages

```tsx
<TractionProvider
  host={host}
  apiKey={apiKey}
  consent={choice === 'accepted'}
  maskAllText
  maskParams={['token']}
>
```

Until `consent` is true, only page views are sent and nothing is kept in the browser. `maskAllText` is for pages that show other people's data: replays keep the layout and hide what the page says. `maskParams` hides the value of these URL parameters everywhere.

## Flags in the first paint

Work the flags out on the server and hand them to the provider:

```tsx
// app/layout.tsx
import { TractionProvider } from '@traction/react';
import { bootstrapFromServer } from '@traction/react/server';

const host = 'https://analytics.example.com';
const apiKey = process.env.NEXT_PUBLIC_TRACTION_KEY!;

export default async function RootLayout({ children }) {
  const flags = await bootstrapFromServer({ host, apiKey, distinctId: user.id });
  return (
    <html lang="en">
      <body>
        <TractionProvider host={host} apiKey={apiKey} distinctId={user.id} {...flags}>{children}</TractionProvider>
      </body>
    </html>
  );
}
```
