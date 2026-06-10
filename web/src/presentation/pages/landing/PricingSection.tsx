import { Check } from 'lucide-react';
import { motion, useAnimation, useInView } from 'motion/react';
import React, { useRef, useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { Button } from '@/components/ui/button';

// Module-level flag — survives remounts, resets only on full page reload
let hasPlayed = false;

const planKeys = ['free', 'pro', 'enterprise'] as const;

const containerVariants = {
  hidden: {},
  visible: { transition: { staggerChildren: 0.1 } },
};

const cardVariants = {
  hidden: { opacity: 0, y: 24 },
  visible: {
    opacity: 1,
    y: 0,
    transition: { duration: 0.5, ease: [0.22, 1, 0.36, 1] as [number, number, number, number] },
  },
};

export function PricingSection() {
  const navigate = useNavigate();
  const { t } = useTranslation('common');
  const ref = useRef(null);
  const controls = useAnimation();
  const inView = useInView(ref, { once: true, amount: 0.2 });

  useEffect(() => {
    if (inView && !hasPlayed) {
      hasPlayed = true;
      controls.start('visible');
    }
  }, [inView, controls]);

  return (
    <section
      id="pricing"
      className="px-4 py-16 md:py-24 max-w-7xl mx-auto w-full scroll-mt-20"
    >
      <div className="text-center mb-12">
        <h2 className="font-display text-3xl md:text-4xl font-bold text-text-primary mb-4">
          {t('landing.pricing.title')}
        </h2>
        <p className="text-text-secondary text-lg max-w-2xl mx-auto font-sans">
          {t('landing.pricing.subtitle')}
        </p>
      </div>

      <motion.div
        ref={ref}
        className="grid grid-cols-1 md:grid-cols-3 gap-6 max-w-5xl mx-auto"
        variants={containerVariants}
        initial="hidden"
        animate={controls}
      >
        {planKeys.map((planKey, i) => {
          const isHighlighted = planKey === 'pro';
          return (
            <motion.div
              key={i}
              variants={cardVariants}
              className={`flex flex-col p-6 rounded-2xl border relative transition-colors duration-300 ${
                isHighlighted
                  ? 'bg-primary/10 border-primary shadow-xl shadow-primary/20 scale-105'
                  : 'bg-surface border-border hover:border-border-strong'
              }`}
            >
              {isHighlighted && (
                <span className="absolute -top-3 left-1/2 -translate-x-1/2 px-3 py-1 bg-primary text-white text-xs font-bold rounded-full font-sans">
                  {t('landing.pricing.popular')}
                </span>
              )}

              <h3 className="font-display text-xl font-bold text-text-primary mb-1">
                {t(`landing.pricing.${planKey}.name`)}
              </h3>
              <p className="text-text-secondary text-sm font-sans mb-4">
                {t(`landing.pricing.${planKey}.description`)}
              </p>

              <div className="flex items-baseline gap-1 mb-6">
                <span
                  className={`text-4xl font-display font-bold ${
                    isHighlighted ? 'text-primary' : 'text-text-primary'
                  }`}
                >
                  {t(`landing.pricing.${planKey}.price`)}
                </span>
                {t(`landing.pricing.${planKey}.period`) && (
                  <span className="text-text-secondary text-sm font-sans">
                    {t(`landing.pricing.${planKey}.period`)}
                  </span>
                )}
              </div>

              <ul className="space-y-3 mb-8 flex-grow">
                {(t(`landing.pricing.${planKey}.features`, { returnObjects: true }) as string[]).map((feature, j) => (
                  <li key={j} className="flex items-center gap-3 text-sm font-sans">
                    <Check className="w-4 h-4 text-primary shrink-0" />
                    <span className="text-text-primary">{feature}</span>
                  </li>
                ))}
              </ul>

              <Button
                variant={isHighlighted ? 'default' : 'outline'}
                className="w-full"
                onClick={() => navigate('/auth/generate')}
              >
                {t(`landing.pricing.${planKey}.cta`)}
              </Button>
            </motion.div>
          );
        })}
      </motion.div>
    </section>
  );
}
