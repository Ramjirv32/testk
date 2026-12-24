import { useEffect, useRef, useState } from 'react';

interface UseWebSocketOptions {
    onMessage?: (data: any) => void;
    onOpen?: () => void;
    onClose?: () => void;
    onError?: (error: Event) => void;
}

export function useWebSocket(url: string, options: UseWebSocketOptions = {}) {
    const [isConnected, setIsConnected] = useState(false);
    const wsRef = useRef<WebSocket | null>(null);
    const reconnectTimeoutRef = useRef<NodeJS.Timeout | undefined>(undefined);
    const optionsRef = useRef(options);
    const hasConnectedRef = useRef(false);
    const intentionalCloseRef = useRef(false);

    useEffect(() => {
        optionsRef.current = options;
    }, [options]);

    useEffect(() => {

        if (!url) {
            console.log('WebSocket URL is empty, skipping connection');
            return;
        }

        const connect = () => {
            try {
                const ws = new WebSocket(url);
                wsRef.current = ws;

                ws.onopen = () => {
                    console.log('WebSocket connected to:', url);
                    setIsConnected(true);
                    hasConnectedRef.current = true;
                    optionsRef.current.onOpen?.();
                };

                ws.onmessage = (event) => {
                    try {
                        const data = JSON.parse(event.data);
                        optionsRef.current.onMessage?.(data);
                    } catch (error) {
                        console.error('Error parsing WebSocket message:', error);
                    }
                };

                ws.onerror = (error) => {
                    // WebSocket Event objects serialize as {} — log the URL instead
                    console.warn(`WebSocket connection failed: ${url}`);
                    optionsRef.current.onError?.(error);
                };

                ws.onclose = (event) => {
                    console.log('WebSocket disconnected');
                    setIsConnected(false);
                    optionsRef.current.onClose?.();

                    // Reconnect on any unexpected close. Skip only the initial failure
                    // (never connected), a deliberate clean close during unmount (1000),
                    // or a socket the cleanup already tore down (wsRef nulled).
                    if (!intentionalCloseRef.current && hasConnectedRef.current && event.code !== 1000 && wsRef.current === ws) {
                        reconnectTimeoutRef.current = setTimeout(() => {
                            console.log('Attempting to reconnect...');
                            connect();
                        }, 5000);
                    }
                };
            } catch (error) {
                console.error('Error creating WebSocket:', error);
            }
        };

        connect();

        return () => {
            intentionalCloseRef.current = true;
            if (reconnectTimeoutRef.current) {
                clearTimeout(reconnectTimeoutRef.current);
            }
            hasConnectedRef.current = false;
            if (wsRef.current) {
                wsRef.current.close(1000, 'Component unmounting');
                wsRef.current = null;
            }
        };
    }, [url]);

    const sendMessage = (data: any) => {
        if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
            wsRef.current.send(JSON.stringify(data));
        } else {
            console.warn('WebSocket is not connected');
        }
    };

    return { isConnected, sendMessage };
}
