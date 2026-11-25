import { Zap, Code, Activity, Users, Key, Globe } from 'lucide-react';
import { motion } from 'motion/react';
import React from 'react';
import { useTranslation } from 'react-i18next';

const featureKeys = [
  { icon: Zap, titleKey: 'landing.features.realtimeCounting.title', descKey: 'landing.features.realtimeCounting.description' },
  { icon: Code, titleKey: 'landing.features.instantApi.title', descKey: 'landing.features.instantApi.description' },
  { icon: Activity, titleKey: 'landing.features.liveEvents.title', descKey: 'landing.features.liveEvents.description' },
  { icon: Users, titleKey: 'landing.features.multiTenant.title', descKey: 'landing.features.multiTenant.description' },
  { icon: Key, titleKey: 'landing.features.apiKeys.title', descKey: 'landing.features.apiKeys.description' },
  { icon: Globe, titleKey: 'landing.features.publicTriggers.title', descKey: 'landing.features.publicTriggers.description' },
];

const containerVariants = {
  hidden: {},
  visible: { transition: { staggerChildren: 0.07 } },
};

const cardVariants = {
  hidden: { opacity: 0, y: 20 },
  visible: {
    opacity: 1,
    y: 0,
    transition: { duration: 0.5, ease: [0.22, 1, 0.36, 1] as [number, number, number, number] },
  },
};

export function FeaturesGrid() {
  const { t } = useTranslation('common');

  return (
    <section
      id="features"
      className="px-4 py-16 md:py-24 max-w-7xl mx-auto w-full scroll-mt-20"
    >
      <div className="text-center mb-12">
        <h2 className="font-display text-3xl md:text-4xl font-bold text-text-primary mb-4">
          {t('landing.features.title')}
        </h2>
        <p className="text-text-secondary text-lg max-w-2xl mx-auto font-sans">
          {t('landing.features.subtitle')}
        </p>
      </div>

      <motion.div
        className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4"
        variants={containerVariants}
        initial="hidden"
        whileInView="visible"
        viewport={{ once: true, margin: '-80px' }}
      >
        {featureKeys.map((feature, i) => {
          const Icon = feature.icon;
          return (
            <motion.div
              key={i}
              variants={cardVariants}
              className="bg-surface border border-border rounded-lg p-6 hover:border-primary/30 transition-colors duration-300"
            >
              <div className="flex items-center justify-center w-10 h-10 rounded-md bg-primary/20 text-primary-text mb-4">
                <Icon className="w-5 h-5" />
              </div>
              <h3 className="font-display font-semibold text-text-primary mb-2">
                {t(feature.titleKey)}
              </h3>
              <p className="text-text-secondary text-sm mt-2 font-sans leading-relaxed">
                {t(feature.descKey)}
              </p>
            </motion.div>
          );
        })}
      </motion.div>
    </section>
  );
}
