package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/NavaneethNem/torrent-watch/clients/thepiratebay"
	"github.com/NavaneethNem/torrent-watch/internal/stream"
	"github.com/NavaneethNem/torrent-watch/ui"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := newRootCommand().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	var debug, persist bool
	var downloadFolder, indexURL string
	root := &cobra.Command{
		Use:           "torrent-watch [search terms]",
		Short:         "Search torrents and stream video in mpv",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			folder, err := configuredDownloadFolder(cmd, downloadFolder)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithCancel(cmd.Context())
			var playback sync.Mutex
			config := ui.Config{
				Client:         thepiratebay.New(indexURL),
				Context:        ctx,
				Debug:          debug,
				Persist:        persist,
				DownloadFolder: folder,
				WithTorrent: func(ctx context.Context, source string, status func(string), use func(ui.VideoSession) error) error {
					playback.Lock()
					defer playback.Unlock()
					session, err := stream.Open(ctx, source, status)
					if err != nil {
						return err
					}
					defer session.Close()
					return use(session)
				},
			}
			program := tea.NewProgram(ui.InitialModel(strings.Join(args, " "), config),
				tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(ctx))
			_, err = program.Run()
			// Wait for playback to release its player, sockets and files before exiting.
			cancel()
			playback.Lock()
			playback.Unlock()
			if cmd.Context().Err() != nil {
				return nil
			}
			return err
		},
	}
	root.Flags().BoolVarP(&debug, "debug", "d", false, "show debug information")
	root.Flags().BoolVarP(&persist, "persist", "p", false, "stay open after handing off a magnet to an external client")
	root.Flags().StringVarP(&downloadFolder, "download-folder", "f", "", "folder for saving .torrent files")
	root.Flags().StringVar(&indexURL, "index-url", "", "base URL of an APIBay-compatible search index")
	root.AddCommand(&cobra.Command{
		Use:   "play <magnet or .torrent file>",
		Short: "Stream a magnet link or local .torrent file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			err := stream.Play(cmd.Context(), args[0], func(status string) {
				fmt.Fprintln(cmd.ErrOrStderr(), status)
			})
			if cmd.Context().Err() != nil {
				return nil
			}
			return err
		},
	})
	return root
}

func configuredDownloadFolder(cmd *cobra.Command, folder string) (string, error) {
	if cmd.Flags().Changed("download-folder") {
		return folder, nil
	}
	config := viper.New()
	config.AddConfigPath(".")
	config.AddConfigPath("$HOME/.config/gotorrent/")
	config.SetConfigName("config")
	config.SetConfigType("toml")
	if err := config.ReadInConfig(); err != nil {
		if _, missing := err.(viper.ConfigFileNotFoundError); !missing {
			return "", fmt.Errorf("read config: %w", err)
		}
	}
	return config.GetString("download-folder"), nil
}
