import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';
import 'package:mobile_app/app/router/routes.dart';
import 'package:mobile_app/core/widgets/app_empty_view.dart';
import 'package:mobile_app/core/widgets/app_error_view.dart';
import 'package:mobile_app/core/widgets/app_loading_view.dart';
import 'package:mobile_app/core/widgets/app_secondary_button.dart';
import 'package:mobile_app/core/widgets/heritage/heritage_section_header.dart';
import 'package:mobile_app/features/articles/domain/articles_repository.dart';
import 'package:mobile_app/features/articles/presentation/article_card.dart';
import 'package:mobile_app/features/articles/presentation/articles_cubit.dart';

/// The newest articles on Home. It loads and fails on its own, so Home never
/// waits for it.
class LatestArticles extends StatefulWidget {
  const LatestArticles({super.key});
  @override
  State<LatestArticles> createState() => _LatestArticlesState();
}

class _LatestArticlesState extends State<LatestArticles>
    with AutomaticKeepAliveClientMixin {
  static const _count = 3;
  late final _cubit = ArticlesCubit(
    context.read<ArticlesRepository>(),
    pageSize: _count,
  )..load();

  // Scrolling away and back must not call the service again.
  @override
  bool get wantKeepAlive => true;

  @override
  void dispose() {
    _cubit.close();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 28, 16, 28),
      child: Column(
        children: [
          const HeritageSectionHeader(
            kicker: 'Bài viết mới',
            title: 'Khám phá thêm câu chuyện Huế',
          ),
          const SizedBox(height: 16),
          BlocBuilder<ArticlesCubit, ArticlesState>(
            bloc: _cubit,
            builder: (context, state) => switch (state.status) {
              ArticlesStatus.loading => const SizedBox(
                height: 160,
                child: AppLoadingView(),
              ),
              ArticlesStatus.failure => AppErrorView(
                title: 'Chưa thể tải bài viết',
                message: state.message,
                onRetry: _cubit.load,
              ),
              ArticlesStatus.ready when state.items.isEmpty =>
                const AppEmptyView(
                  title: 'Chưa có bài viết',
                  message: 'Bài viết mới sẽ hiển thị tại đây.',
                ),
              ArticlesStatus.ready => Column(
                children: [
                  for (final article in state.items.take(_count))
                    ArticleCard(article: article),
                ],
              ),
            },
          ),
          const SizedBox(height: 4),
          AppSecondaryButton(
            label: 'Xem tất cả bài viết',
            onPressed: () => context.push(AppRoutes.articles),
          ),
        ],
      ),
    );
  }
}
