import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { StickerId } from '../types/unalone';

interface StickerArtworkProps {
  stickerId: StickerId;
  size?: number;
  showLabel?: boolean;
  label?: string;
}

/**
 * Original minimal geometric artwork for the Warm Circle starter sticker pack.
 * Ideas match docs/ui-ux-spec.md §9:
 *  - wave: A smiling circle waving
 *  - on_my_way: A circle with a tiny backpack
 *  - here: A circle holding a small flag
 *  - chai: Two circles sharing cups
 *  - shy: A circle peeking out
 *  - thanks: Two circles high-fiving
 */
export function StickerArtwork({
  stickerId,
  size = 56,
  showLabel = false,
  label,
}: StickerArtworkProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);
  const scale = size / 56;

  const circleColor = theme.colors.accentSoft;
  const ink = theme.colors.accent;
  const bodyColor = theme.isDark ? '#93C5FD' : '#BFDBFE';
  const bodyColorAlt = theme.isDark ? '#7DD3FC' : '#DBEAFE';
  const cupColor = '#FFFFFF';

  const renderIllustration = () => {
    switch (stickerId) {
      case 'wave':
        return (
          <View style={[styles.canvas, { width: size, height: size }]}>
            <View
              style={[
                styles.head,
                {
                  width: 34 * scale,
                  height: 34 * scale,
                  borderRadius: 17 * scale,
                  backgroundColor: bodyColor,
                  borderColor: ink,
                  borderWidth: 1.5 * scale,
                },
              ]}
            >
              <View style={styles.eyesRow}>
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
              </View>
              <View
                style={[
                  styles.smile,
                  {
                    width: 10 * scale,
                    height: 5 * scale,
                    borderBottomWidth: 1.8 * scale,
                    borderColor: ink,
                  },
                ]}
              />
            </View>
            {/* Waving hand */}
            <View
              style={{
                position: 'absolute',
                right: 4 * scale,
                top: 12 * scale,
                width: 10 * scale,
                height: 16 * scale,
                borderRadius: 5 * scale,
                backgroundColor: bodyColor,
                borderWidth: 1.5 * scale,
                borderColor: ink,
                transform: [{ rotate: '22deg' }],
              }}
            />
          </View>
        );

      case 'on_my_way':
        return (
          <View style={[styles.canvas, { width: size, height: size }]}>
            {/* Tiny backpack */}
            <View
              style={{
                position: 'absolute',
                left: 8 * scale,
                top: 22 * scale,
                width: 14 * scale,
                height: 18 * scale,
                borderRadius: 5 * scale,
                backgroundColor: ink,
              }}
            />
            <View
              style={[
                styles.head,
                {
                  width: 32 * scale,
                  height: 32 * scale,
                  borderRadius: 16 * scale,
                  backgroundColor: bodyColor,
                  borderColor: ink,
                  borderWidth: 1.5 * scale,
                  marginLeft: 8 * scale,
                },
              ]}
            >
              <View style={styles.eyesRow}>
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
              </View>
            </View>
            {/* Motion dashes */}
            <View
              style={{
                position: 'absolute',
                bottom: 8 * scale,
                left: 12 * scale,
                width: 14 * scale,
                height: 2 * scale,
                borderRadius: 2,
                backgroundColor: ink,
                opacity: 0.55,
              }}
            />
          </View>
        );

      case 'here':
        return (
          <View style={[styles.canvas, { width: size, height: size }]}>
            {/* Flag pole & pennant */}
            <View
              style={{
                position: 'absolute',
                right: 12 * scale,
                top: 6 * scale,
                width: 2 * scale,
                height: 28 * scale,
                backgroundColor: ink,
              }}
            />
            <View
              style={{
                position: 'absolute',
                right: 2 * scale,
                top: 7 * scale,
                width: 12 * scale,
                height: 9 * scale,
                borderRadius: 2 * scale,
                backgroundColor: ink,
              }}
            />
            <View
              style={[
                styles.head,
                {
                  width: 32 * scale,
                  height: 32 * scale,
                  borderRadius: 16 * scale,
                  backgroundColor: bodyColor,
                  borderColor: ink,
                  borderWidth: 1.5 * scale,
                  marginRight: 8 * scale,
                  marginTop: 8 * scale,
                },
              ]}
            >
              <View style={styles.eyesRow}>
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
              </View>
              <View
                style={[
                  styles.smile,
                  {
                    width: 9 * scale,
                    height: 4.5 * scale,
                    borderBottomWidth: 1.6 * scale,
                    borderColor: ink,
                  },
                ]}
              />
            </View>
          </View>
        );

      case 'chai':
        return (
          <View style={[styles.canvas, { width: size, height: size }]}>
            <View style={{ flexDirection: 'row', alignItems: 'center', gap: 4 * scale }}>
              <View
                style={[
                  styles.head,
                  {
                    width: 22 * scale,
                    height: 22 * scale,
                    borderRadius: 11 * scale,
                    backgroundColor: bodyColor,
                    borderColor: ink,
                    borderWidth: 1.4 * scale,
                  },
                ]}
              />
              <View
                style={[
                  styles.head,
                  {
                    width: 22 * scale,
                    height: 22 * scale,
                    borderRadius: 11 * scale,
                    backgroundColor: bodyColorAlt,
                    borderColor: ink,
                    borderWidth: 1.4 * scale,
                  },
                ]}
              />
            </View>
            {/* Two tiny cups */}
            <View style={{ flexDirection: 'row', gap: 8 * scale, marginTop: -2 * scale }}>
              <View
                style={{
                  width: 9 * scale,
                  height: 10 * scale,
                  borderBottomLeftRadius: 3 * scale,
                  borderBottomRightRadius: 3 * scale,
                  backgroundColor: cupColor,
                  borderColor: ink,
                  borderWidth: 1.4 * scale,
                }}
              />
              <View
                style={{
                  width: 9 * scale,
                  height: 10 * scale,
                  borderBottomLeftRadius: 3 * scale,
                  borderBottomRightRadius: 3 * scale,
                  backgroundColor: cupColor,
                  borderColor: ink,
                  borderWidth: 1.4 * scale,
                }}
              />
            </View>
          </View>
        );

      case 'shy':
        return (
          <View style={[styles.canvas, { width: size, height: size, overflow: 'hidden', borderRadius: size / 2 }]}>
            {/* Circle peeking over soft horizon */}
            <View
              style={[
                styles.head,
                {
                  width: 34 * scale,
                  height: 34 * scale,
                  borderRadius: 17 * scale,
                  backgroundColor: bodyColor,
                  borderColor: ink,
                  borderWidth: 1.5 * scale,
                  marginTop: 14 * scale,
                  justifyContent: 'flex-start',
                  paddingTop: 8 * scale,
                },
              ]}
            >
              <View style={styles.eyesRow}>
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
                <View style={[styles.eye, { backgroundColor: ink, width: 3.5 * scale, height: 3.5 * scale }]} />
              </View>
            </View>
            <View
              style={{
                position: 'absolute',
                bottom: 0,
                left: 0,
                right: 0,
                height: 18 * scale,
                backgroundColor: bodyColorAlt,
                borderTopWidth: 1.5 * scale,
                borderTopColor: ink,
              }}
            />
          </View>
        );

      case 'thanks':
      default:
        return (
          <View style={[styles.canvas, { width: size, height: size }]}>
            {/* Tiny sparkle above high five */}
            <View
              style={{
                position: 'absolute',
                top: 8 * scale,
                width: 6 * scale,
                height: 6 * scale,
                borderRadius: 3 * scale,
                backgroundColor: ink,
              }}
            />
            <View style={{ flexDirection: 'row', alignItems: 'center', marginTop: 10 * scale }}>
              <View
                style={[
                  styles.head,
                  {
                    width: 24 * scale,
                    height: 24 * scale,
                    borderRadius: 12 * scale,
                    backgroundColor: bodyColor,
                    borderColor: ink,
                    borderWidth: 1.4 * scale,
                    marginRight: -3 * scale,
                  },
                ]}
              />
              <View
                style={{
                  width: 8 * scale,
                  height: 16 * scale,
                  borderRadius: 4 * scale,
                  backgroundColor: ink,
                  zIndex: 2,
                  marginTop: -12 * scale,
                }}
              />
              <View
                style={[
                  styles.head,
                  {
                    width: 24 * scale,
                    height: 24 * scale,
                    borderRadius: 12 * scale,
                    backgroundColor: bodyColorAlt,
                    borderColor: ink,
                    borderWidth: 1.4 * scale,
                    marginLeft: -3 * scale,
                  },
                ]}
              />
            </View>
          </View>
        );
    }
  };

  return (
    <View style={styles.wrapper}>
      <View
        style={[
          styles.bubble,
          {
            width: size,
            height: size,
            borderRadius: size / 2,
            backgroundColor: circleColor,
          },
        ]}
        accessibilityElementsHidden
        importantForAccessibility="no-hide-descendants"
      >
        {renderIllustration()}
      </View>
      {showLabel && label ? (
        <Text
          style={[
            theme.typography.caption,
            styles.label,
            { color: theme.colors.text },
          ]}
        >
          {label}
        </Text>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrapper: {
    alignItems: 'center',
  },
  bubble: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  canvas: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  head: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  eyesRow: {
    flexDirection: 'row',
    gap: 6,
  },
  eye: {
    borderRadius: 99,
  },
  smile: {
    marginTop: 2,
    borderBottomLeftRadius: 99,
    borderBottomRightRadius: 99,
  },
  label: {
    marginTop: 4,
    textAlign: 'center',
  },
});
