import React, { useRef } from 'react';
import { Animated, Pressable, StyleSheet, Text, View } from 'react-native';
import { useApp } from '../context/AppContext';
import { STARTER_STICKERS } from '../data/mockData';
import { useReducedMotion } from '../hooks/useReducedMotion';
import { useTheme } from '../hooks/useTheme';
import { Sticker, StickerId } from '../types/unalone';
import { StickerArtwork } from './StickerArtwork';

interface StickerPickerProps {
  onSelect: (stickerId: StickerId) => void;
  title?: string;
}

function StickerButton({
  sticker,
  onSelect,
}: {
  sticker: Sticker;
  onSelect: (stickerId: StickerId) => void;
}) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);
  const reducedMotion = useReducedMotion();
  const scale = useRef(new Animated.Value(1)).current;

  const handlePress = () => {
    if (!reducedMotion) {
      Animated.sequence([
        Animated.timing(scale, {
          toValue: 0.92,
          duration: 80,
          useNativeDriver: true,
        }),
        Animated.timing(scale, {
          toValue: 1,
          duration: 140,
          useNativeDriver: true,
        }),
      ]).start();
    }
    onSelect(sticker.id);
  };

  return (
    <Animated.View style={[styles.tileWrap, { transform: [{ scale }] }]}>
      <Pressable
        onPress={handlePress}
        accessibilityRole="button"
        accessibilityLabel={sticker.accessibilityLabel}
        accessibilityHint={`Sends the ${sticker.name} sticker`}
        style={({ pressed }) => [
          styles.tile,
          {
            minHeight: theme.minTouchTarget,
            minWidth: theme.minTouchTarget,
            backgroundColor: theme.colors.surfaceMuted,
            borderRadius: theme.radii.card,
            borderColor: theme.colors.border,
            padding: theme.spacing.xs,
          },
          pressed && { opacity: 0.85 },
        ]}
      >
        <StickerArtwork stickerId={sticker.id} size={48} />
        <Text
          style={[
            theme.typography.caption,
            styles.tileLabel,
            { color: theme.colors.text },
          ]}
          numberOfLines={2}
        >
          {sticker.label}
        </Text>
      </Pressable>
    </Animated.View>
  );
}

export function StickerPicker({ onSelect, title = 'Send a sticker' }: StickerPickerProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  return (
    <View
      style={[
        styles.container,
        {
          backgroundColor: theme.colors.card,
          borderColor: theme.colors.border,
          borderRadius: theme.radii.card,
          padding: theme.spacing.sm,
        },
      ]}
    >
      <Text
        style={[
          theme.typography.caption,
          styles.heading,
          { color: theme.colors.textSecondary },
        ]}
      >
        {title}
      </Text>
      <View style={styles.grid}>
        {STARTER_STICKERS.map((sticker) => (
          <StickerButton key={sticker.id} sticker={sticker} onSelect={onSelect} />
        ))}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    borderWidth: StyleSheet.hairlineWidth,
  },
  heading: {
    marginBottom: 8,
  },
  grid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    justifyContent: 'space-between',
    gap: 8,
  },
  tileWrap: {
    width: '31%',
    minWidth: 88,
    flexGrow: 0,
  },
  tile: {
    alignItems: 'center',
    justifyContent: 'center',
    borderWidth: StyleSheet.hairlineWidth,
  },
  tileLabel: {
    marginTop: 6,
    textAlign: 'center',
  },
});
