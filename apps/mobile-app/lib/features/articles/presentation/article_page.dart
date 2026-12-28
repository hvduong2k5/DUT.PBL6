import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/theme/app_colors.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_mobile_header.dart';
import 'package:mobile_app/core/widgets/app_secondary_button.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_surface.dart';
import 'package:mobile_app/features/articles/domain/article_markdown.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';
import 'package:mobile_app/features/articles/presentation/article_card.dart';
import 'package:mobile_app/features/articles/presentation/article_photo.dart';
import 'package:mobile_app/features/articles/presentation/articles_cubit.dart';
import 'package:url_launcher/url_launcher.dart';

class ArticlePage extends StatelessWidget {
  const ArticlePage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: const AppMobileHeader(title: 'Bài viết', showBack: true),
    body: HeritageSurface(
      child: SafeArea(
        child: BlocBuilder<ArticleCubit, ArticleState>(
          builder: (context, state) => switch (state.status) {
            ArticleStatus.loading => const AppLoadingView(),
            ArticleStatus.notFound => Center(
              child: SingleChildScrollView(
                child: AppEmptyView(
                  title: 'Không tìm thấy bài viết',
                  message: 'Bài viết không tồn tại hoặc chưa được xuất bản.',
                  action: _allArticles(context),
                ),
              ),
            ),
            ArticleStatus.failure => AppErrorView(
              title: 'Chưa thể tải bài viết',
              message: state.message,
              onRetry: () => context.read<ArticleCubit>().load(slug),
            ),
            ArticleStatus.ready => _Content(state.article!),
          },
        ),
      ),
    ),
  );
}

Widget _allArticles(BuildContext context) => AppSecondaryButton(
  label: 'Xem tất cả bài viết',
  onPressed: () => context.go(AppRoutes.articles),
);

class _Content extends StatelessWidget {
  const _Content(this.article);
  final Article article;

  @override
  Widget build(BuildContext context) => ListView(
    padding: const EdgeInsets.all(20),
    children: [
      ArticleMeta(article),
      const SizedBox(height: 8),
      Semantics(
        header: true,
        child: Text(
          article.title,
          style: Theme.of(context).textTheme.headlineMedium,
        ),
      ),
      if (article.summary.isNotEmpty) ...[
        const SizedBox(height: 10),
        Text(
          article.summary,
          style: const TextStyle(
            fontSize: 16,
            height: 1.6,
            color: AppColors.textMuted,
          ),
        ),
      ],
      const SizedBox(height: 20),
      for (final image in article.images)
        ArticlePhoto(fileId: image.fileId, alt: image.alt),
      for (final block in parseArticleBody(article.body))
        if (block.image != null || block.imageFileId != null)
          ArticlePhoto(
            fileId: block.imageFileId,
            url: block.image,
            alt: block.alt,
          )
        else
          _TextBlock(block),
      const SizedBox(height: 12),
      _allArticles(context),
    ],
  );
}

class _TextBlock extends StatefulWidget {
  const _TextBlock(this.block);
  final ArticleBlock block;
  @override
  State<_TextBlock> createState() => _TextBlockState();
}

class _TextBlockState extends State<_TextBlock> {
  late final _taps = {
    for (final span in widget.block.spans)
      if (span.link case final link?)
        span: TapGestureRecognizer()..onTap = () => _open(link),
  };

  @override
  void dispose() {
    for (final tap in _taps.values) {
      tap.dispose();
    }
    super.dispose();
  }

  Future<void> _open(String link) async {
    if (link.startsWith('/')) {
      context.push(link);
      return;
    }
    var opened = false;
    try {
      opened = await launchUrl(
        Uri.parse(link),
        mode: LaunchMode.externalApplication,
      );
    } catch (_) {
      // Reported below, like any other link the device cannot open.
    }
    if (opened || !mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(
        content: Text('Chưa thể mở liên kết trên thiết bị. Vui lòng thử lại.'),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final text = Theme.of(context).textTheme;
    final heading = widget.block.heading;
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Semantics(
        header: heading > 0,
        child: Text.rich(
          TextSpan(
            children: [
              for (final span in widget.block.spans)
                TextSpan(
                  text: span.text,
                  recognizer: _taps[span],
                  style: TextStyle(
                    fontWeight: span.bold ? FontWeight.w700 : null,
                    fontStyle: span.italic ? FontStyle.italic : null,
                    fontFamily: span.code ? 'monospace' : null,
                    color: span.link == null ? null : AppColors.brickRed,
                    decoration: span.link == null
                        ? null
                        : TextDecoration.underline,
                  ),
                ),
            ],
          ),
          style: switch (heading) {
            1 => text.headlineMedium,
            2 => text.titleLarge,
            3 => text.titleMedium,
            _ => const TextStyle(fontSize: 16, height: 1.7),
          },
        ),
      ),
    );
  }
}
