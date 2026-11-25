import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CodeBlock } from './docs/CodeBlock';

type TabType = 'curl' | 'nodejs' | 'python';

interface IntegrationGuideProps {
  triggerId: string;
}

const tabs: { id: TabType; label: string; language: string }[] = [
  { id: 'curl', label: 'cURL', language: 'bash' },
  { id: 'nodejs', label: 'Node.js', language: 'javascript' },
  { id: 'python', label: 'Python', language: 'python' },
];

const getApiBaseUrl = (): string => {
  const envUrl = import.meta.env.VITE_API_BASE_URL as string | undefined;
  if (envUrl?.startsWith('http')) {
    // Absolute URL configured → strip trailing /api/v1 to get origin, then rebuild
    return envUrl.replace(/\/api\/v1\/?$/, '') + '/api/v1';
  }
  return `${window.location.origin}/api/v1`;
};

export const IntegrationGuide: React.FC<IntegrationGuideProps> = ({ triggerId }) => {
  const { t } = useTranslation('triggers');
  const [activeTab, setActiveTab] = useState<TabType>('curl');

  const apiBase = getApiBaseUrl();
  const eventUrl = `${apiBase}/triggers/${triggerId}/events`;

  const codeExamples: Record<TabType, string> = {
    curl: `curl -X POST "${eventUrl}" \\
  -H "X-API-Key: sk_your_api_key" \\
  -H "Content-Type: application/json" \\
  -d '{"metadata": {"source": "my-app"}}'`,

    nodejs: `// Using fetch (Node.js 18+)
const response = await fetch(
  "${eventUrl}",
  {
    method: "POST",
    headers: {
      "X-API-Key": "sk_your_api_key",
      "Content-Type": "application/json",
    },
    body: JSON.stringify({
      metadata: { source: "my-app" },
    }),
  }
);

const data = await response.json();
console.log("Event created:", data);

// Or using axios
import axios from "axios";

const { data } = await axios.post(
  "${eventUrl}",
  { metadata: { source: "my-app" } },
  {
    headers: {
      "X-API-Key": "sk_your_api_key",
    },
  }
);`,

    python: `import requests

response = requests.post(
    "${eventUrl}",
    headers={
        "X-API-Key": "sk_your_api_key",
        "Content-Type": "application/json",
    },
    json={"metadata": {"source": "my-app"}},
)

data = response.json()
print("Event created:", data)

# Or using httpx (async)
import httpx

async with httpx.AsyncClient() as client:
    response = await client.post(
        "${eventUrl}",
        headers={"X-API-Key": "sk_your_api_key"},
        json={"metadata": {"source": "my-app"}},
    )
    data = response.json()`,
  };

  const activeTabConfig = tabs.find(tab => tab.id === activeTab)!;

  return (
    <>
      <h2 className="text-sm font-medium uppercase tracking-wider text-text-secondary mb-3 px-1">
        {t('details.sections.integration')}
      </h2>
      <div className="rounded-lg border border-border bg-surface p-4 space-y-4">
        <p className="text-text-secondary text-sm">{t('details.integration.title')}</p>

        {/* Tabs */}
        <div className="flex items-center gap-2 border-b border-border overflow-x-auto">
          {tabs.map((tab) => (
            <button
              key={tab.id}
              onClick={() => setActiveTab(tab.id)}
              className={`px-3 py-2 text-sm font-medium border-b-2 whitespace-nowrap transition-colors ${
                activeTab === tab.id
                  ? 'text-text-primary border-primary'
                  : 'text-text-secondary border-transparent hover:text-text-primary'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>

        {/* Code Block */}
        <CodeBlock
          code={codeExamples[activeTab]}
          language={activeTabConfig.language}
        />
      </div>
    </>
  );
};
