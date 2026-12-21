import { useState } from 'react';
import { Eye, EyeOff } from 'lucide-react';
import { toast } from 'sonner';
import { api } from '@/lib/api';
import { INSTALL_METHODS, installSteps, serverOrigin, type InstallMethod } from '@/lib/install';
import { useApp } from '@/context/AppContext';
import { CodeBlock } from '@/components/CodeBlock';
import { Card } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { useConfirm } from '@/components/ui/confirm';
import { CopyButton } from '@/components/ui/copy-button';
import { errorMessage, Tabs } from '@/components/ui/page';
import { SectionHead, useCanAdmin } from './form';

export function KeySettings() {
  const { currentProject, refreshProjects } = useApp();
  const confirm = useConfirm();
  const canAdmin = useCanAdmin();
  const [method, setMethod] = useState<InstallMethod>('html');
  if (!currentProject) return null;

  const rotate = async () => {
    const ok = await confirm({
      title: 'Replace both keys?',
      description: 'The current keys stop working at once. Apps that use them send nothing until you put the new ones in and deploy.',
      action: 'Replace keys',
    });
    if (!ok) return;
    try {
      await api.rotateProjectKeys(currentProject.id);
      await refreshProjects();
      toast.success('New keys are ready. Update your apps.');
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <div className="space-y-5">
      <Card>
        <SectionHead
          title="Keys"
          action={canAdmin && <Button variant="secondary" size="sm" onClick={rotate}>Replace keys</Button>}
        />
        <div className="space-y-5 px-5 pb-5">
          <KeyRow name="Public key" value={currentProject.public_write_key} hint="Goes in your website or app, where anyone can see it. It can send events and read flags, and nothing else." />
          {currentProject.secret_api_key && (
            <KeyRow name="Secret key" secret value={currentProject.secret_api_key} hint="For your servers only. Never put it in a browser, a mobile app or a repository." />
          )}
        </div>
      </Card>

      {currentProject.is_demo ? (
        <Card>
          <SectionHead title="Install" description="The sample project takes no events, so its keys send nothing. Switch to a project of your own to connect an app." />
        </Card>
      ) : (
        <Card>
          <SectionHead title="Install" />
          <div className="px-5 pb-5">
            <Tabs label="Where the events come from" value={method} onChange={setMethod} tabs={INSTALL_METHODS} />
            <div className="mt-4 space-y-5">
              {installSteps(method, serverOrigin(), currentProject.public_write_key).map((s) => (
                <div key={s.text}>
                  <p className="mb-2.5 text-sm">{s.text}</p>
                  <CodeBlock code={s.code} file={s.file} wrap={method === 'agent'} />
                </div>
              ))}
            </div>
          </div>
        </Card>
      )}
    </div>
  );
}

function KeyRow({ name, value, hint, secret }: { name: string; value: string; hint: string; secret?: boolean }) {
  const [shown, setShown] = useState(!secret);
  return (
    <div>
      <div className="mb-1.5 text-xs font-medium">{name}</div>
      <div className="flex h-9 items-center gap-1 rounded-lg border border-border bg-surface-elevated pl-3 pr-1">
        <code className="min-w-0 flex-1 truncate">{shown ? value : `${value.slice(0, 3)}${'•'.repeat(24)}`}</code>
        {secret && (
          <Button variant="ghost" size="icon" className="h-7 w-7" title={shown ? `Hide ${name.toLowerCase()}` : `Show ${name.toLowerCase()}`} onClick={() => setShown(!shown)}>
            {shown ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
          </Button>
        )}
        <CopyButton text={value} label={`Copy ${name.toLowerCase()}`} />
      </div>
      <p className="mt-1.5 text-xs text-muted">{hint}</p>
    </div>
  );
}
