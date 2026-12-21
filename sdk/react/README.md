# @traction/react

Lightweight React & Next.js SDK for Traction Analytics, Feature Flags Pro, SSR bootstrapping, and Experiments.

```tsx
// app/layout.tsx (Next.js Server Component — zero flicker!)
import { TractionProvider, bootstrapFromServer } from '@traction/react';

export default async function RootLayout({ children }) {
  const bootstrap = await bootstrapFromServer({
    apiKey: process.env.NEXT_PUBLIC_TRACTION_KEY!,
    host: 'https://analytics.yourdomain.com',
    distinctId: currentUser.id,
    properties: { plan: currentUser.plan },
  });

  return (
    <TractionProvider
      apiKey={process.env.NEXT_PUBLIC_TRACTION_KEY!}
      host="https://analytics.yourdomain.com"
      distinctId={currentUser.id}
      {...bootstrap}
    >
      {children}
    </TractionProvider>
  );
}
```

```tsx
import { FeatureGate, useFeatureFlag, useFeatureFlagPayload } from '@traction/react';

function CheckoutButton() {
  const enabled = useFeatureFlag('new-checkout', false);
  const config = useFeatureFlagPayload<{ label: string }>('new-checkout');
  return (
    <FeatureGate flag="new-checkout" fallback={<button>Buy</button>}>
      <button>{config?.label ?? (enabled ? 'Instant Checkout' : 'Buy')}</button>
    </FeatureGate>
  );
}
```
