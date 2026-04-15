// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import manifest from 'manifest';
import React from 'react';
import type {Store} from 'redux';

import type {GlobalState} from '@mattermost/types/store';

import type {PluginRegistry} from 'types/mattermost-webapp';

import {MissionPanel, wsEventName} from './components/mission_panel';

export default class Plugin {
    public initialize(
        registry: PluginRegistry,
        // eslint-disable-next-line @typescript-eslint/no-unused-vars
        _store: Store<GlobalState>,
    ): void {
        registry.registerRootComponent(MissionPanel);

        registry.registerChannelHeaderButtonAction(
            React.createElement(
                'span',
                {
                    style: {
                        fontWeight: 600,
                        fontSize: '12px',
                        padding: '0 4px',
                    },
                },
                'Mission',
            ),
            () => {
                window.dispatchEvent(new CustomEvent('channel-mission-demo:open'));
            },
            'Mission state (PSA)',
            'Show mission metadata stored as a property-system value for this channel',
        );

        registry.registerChannelHeaderMenuAction(
            React.createElement('span', null, 'Mission panel'),
            // eslint-disable-next-line @typescript-eslint/no-unused-vars
            (channelID: string) => {
                window.dispatchEvent(new CustomEvent('channel-mission-demo:open'));
            },
        );

        registry.registerWebSocketEventHandler(wsEventName, (msg) => {
            const data = (msg as {data?: {channel_id?: string}}).data;
            window.dispatchEvent(new CustomEvent('channel-mission-demo:ws', {detail: data || {}}));
        });
    }

    // eslint-disable-next-line @typescript-eslint/no-empty-function
    public uninitialize(): void {}
}

declare global {
    interface Window {
        registerPlugin(pluginId: string, plugin: Plugin): void;
    }
}

window.registerPlugin(manifest.id, new Plugin());
