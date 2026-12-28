import React, { useEffect, useRef } from 'react';
import { Animated, StyleSheet, View } from 'react-native';
import { useApp } from '../context/AppContext';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { useTheme } from '../hooks/useTheme';

interface LoadingCardsProps {
  count?: number;
}

/**
 * Calm placeholder cards shown while meetups load.
 * Pulse animation is automatically disabled when Reduced Motion is enabled.
 */
export function LoadingCards({ count = 3 }: LoadingCardsProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);
  const reducedMotion = useReducedMotion();
  const opacity = useRef(new Animated.Value(reducedMotion ? 0.75 : 0.55)).current;

  useEffect(() => {
    if (reducedMotion) {
      opacity.setValue(0.75);
      return;
    }

    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(opacity, {
          toValue: 0.95,
          duration: 750,
          useNativeDriver: true,
        }),
        Animated.timing(opacity, {
          toValue: 0.5,
          duration: 750,
          useNativeDriver: true,
        }),
      ])
    );
    loop.start();
    return () => loop.stop();
  }, [reducedMotion, opacity]);

  return (
    <View
      accessible
      accessibilityRole="progressbar"
      accessibilityLabel="Loading nearby meetups"
      style={styles.container}
    >
      {Array.from({ length: count }).map((_, index) => (
        <Animated.View
          key={index}
          style={[
            styles.card,
            {
              opacity,
              backgroundColor: theme.colors.card,
              borderColor: theme.colors.border,
              borderRadius: theme.radii.card,
              padding: theme.spacing.sm,
              marginBottom: theme.spacing.sm,
            },
          ]}
        >
          <View
            style={[
              styles.row,
              { marginBottom: theme.spacing.xs },
            ]}
          >
            <View
              style={[
                styles.pill,
                { backgroundColor: theme.colors.surfaceMuted, width: 96 },
              ]}
            />
            <View
              style={[
                styles.pill,
                { backgroundColor: theme.colors.surfaceMuted, width: 68 },
              ]}
            />
          </View>
          <View
            style={[
              styles.line,
              {
                backgroundColor: theme.colors.surfaceMuted,
                width: '78%',
                height: 20,
                marginBottom: theme.spacing.xs,
              },
            ]}
          />
          <View
            style={[
              styles.line,
              {
                backgroundColor: theme.colors.surfaceMuted,
                width: '92%',
                height: 14,
                marginBottom: theme.spacing.tight,
              },
            ]}
          />
          <View
            style={[
              styles.line,
              {
                backgroundColor: theme.colors.surfaceMuted,
                width: '54%',
                height: 14,
              },
            ]}
          />
        </Animated.View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    width: '100%',
  },
  card: {
    borderWidth: StyleSheet.hairlineWidth,
  },
  row: {
    flexDirection: 'row',
    gap: 8,
  },
  pill: {
    height: 24,
    borderRadius: 9999,
  },
  line: {
    borderRadius: 8,
  },
});
