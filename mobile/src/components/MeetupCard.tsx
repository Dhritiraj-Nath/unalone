import React from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { Ionicons } from '@expo/vector-icons';
import { useApp } from '../context/AppContext';
import { useTheme } from '../hooks/useTheme';
import { Meetup } from '../types/unalone';
import { StatusBadge } from './StatusBadge';
import { WarmCard } from './WarmCard';

interface MeetupCardProps {
  meetup: Meetup;
  onPress: () => void;
  showPrivacyLine?: boolean;
  pendingRequestCount?: number;
}

export function MeetupCard({
  meetup,
  onPress,
  showPrivacyLine = false,
  pendingRequestCount = 0,
}: MeetupCardProps) {
  const { preview } = useApp();
  const theme = useTheme(preview.themeOverride);

  const isMember =
    meetup.membership_status === 'creator' || meetup.membership_status === 'joined';
  const spotsLeft = Math.max(0, meetup.max_capacity - meetup.participant_count);
  const isFull = spotsLeft === 0 && meetup.status === 'active';

  const primaryBadge = () => {
    if (meetup.status === 'closed') {
      return <StatusBadge kind="closed" />;
    }
    if (meetup.membership_status === 'creator') {
      return <StatusBadge kind="hosting" />;
    }
    if (meetup.membership_status === 'joined') {
      return <StatusBadge kind="joined" />;
    }
    if (meetup.membership_status === 'pending') {
      return <StatusBadge kind="pending" />;
    }
    if (meetup.membership_status === 'rejected') {
      return <StatusBadge kind="rejected" />;
    }
    if (isFull) {
      return <StatusBadge kind="full" />;
    }
    return <StatusBadge kind={meetup.mode} />;
  };

  const spotsSummary =
    meetup.status === 'closed'
      ? `${meetup.participant_count} joined`
      : isFull
        ? 'No spots left'
        : `${spotsLeft} ${spotsLeft === 1 ? 'spot' : 'spots'} left`;

  const a11ySummary = `${meetup.title}, ${meetup.activity_category}, ${meetup.approximate_area}${
    meetup.start_time ? `, ${meetup.start_time}` : ''
  }, ${spotsSummary}.`;

  return (
    <WarmCard
      onPress={onPress}
      accessibilityLabel={a11ySummary}
      accessibilityHint="Opens meetup details"
      style={styles.card}
    >
      <View style={styles.topRow}>
        <View style={styles.badges}>
          {primaryBadge()}
          <View
            style={[
              styles.categoryChip,
              {
                backgroundColor: theme.colors.surfaceMuted,
                borderRadius: theme.radii.pill,
                paddingHorizontal: theme.spacing.xs + 2,
                paddingVertical: theme.spacing.tight,
              },
            ]}
          >
            <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
              {meetup.activity_category}
            </Text>
          </View>
        </View>
        {pendingRequestCount > 0 && meetup.status === 'active' ? (
          <View
            accessible
            accessibilityLabel={`${pendingRequestCount} pending join ${
              pendingRequestCount === 1 ? 'request' : 'requests'
            }`}
            style={[
              styles.pendingPill,
              {
                backgroundColor: theme.colors.warningBg,
                borderRadius: theme.radii.pill,
              },
            ]}
          >
            <Ionicons
              name="mail-unread-outline"
              size={13}
              color={theme.colors.warningText}
              style={{ marginRight: 4 }}
              accessibilityElementsHidden
              importantForAccessibility="no"
            />
            <Text style={[theme.typography.caption, { color: theme.colors.warningText }]}>
              {pendingRequestCount} waiting
            </Text>
          </View>
        ) : null}
      </View>

      <Text
        style={[
          theme.typography.sectionTitle,
          { color: theme.colors.text, marginTop: theme.spacing.xs },
        ]}
      >
        {meetup.title}
      </Text>

      <View style={[styles.metaRow, { marginTop: theme.spacing.xs }]}>
        <Ionicons
          name="location-outline"
          size={16}
          color={theme.colors.textSecondary}
          style={styles.metaIcon}
          accessibilityElementsHidden
          importantForAccessibility="no"
        />
        <Text
          style={[
            theme.typography.caption,
            styles.metaText,
            { color: theme.colors.textSecondary },
          ]}
        >
          {isMember && meetup.exact_venue
            ? meetup.exact_venue.name
            : meetup.approximate_area}
        </Text>
      </View>

      <View style={[styles.metaRow, { marginTop: theme.spacing.tight }]}>
        <Ionicons
          name="people-outline"
          size={16}
          color={theme.colors.textSecondary}
          style={styles.metaIcon}
          accessibilityElementsHidden
          importantForAccessibility="no"
        />
        <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
          {spotsSummary}
          {meetup.start_time ? ` · ${meetup.start_time}` : ''}
        </Text>
      </View>

      {showPrivacyLine && !isMember && meetup.status === 'active' ? (
        <View
          style={[
            styles.privacyRow,
            {
              marginTop: theme.spacing.xs,
              paddingTop: theme.spacing.xs,
              borderTopColor: theme.colors.border,
            },
          ]}
        >
          <Ionicons
            name="shield-checkmark-outline"
            size={14}
            color={theme.colors.textSecondary}
            style={{ marginRight: 6 }}
            accessibilityElementsHidden
            importantForAccessibility="no"
          />
          <Text style={[theme.typography.caption, { color: theme.colors.textSecondary }]}>
            Exact venue shown after you join.
          </Text>
        </View>
      ) : null}
    </WarmCard>
  );
}

const styles = StyleSheet.create({
  card: {
    marginBottom: 12,
  },
  topRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    flexWrap: 'wrap',
    gap: 8,
  },
  badges: {
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: 8,
  },
  categoryChip: {
    alignSelf: 'flex-start',
  },
  pendingPill: {
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  metaRow: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  metaIcon: {
    marginRight: 6,
  },
  metaText: {
    flex: 1,
  },
  privacyRow: {
    flexDirection: 'row',
    alignItems: 'center',
    borderTopWidth: StyleSheet.hairlineWidth,
  },
});
